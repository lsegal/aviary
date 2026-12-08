package projects

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/store"
)

// seedTargetData gives m a work state, transcripts and clones for o/r and
// for the projects beside it, returning the clone directories by job key.
func seedTargetData(t *testing.T, m *Manager) map[string]string {
	t.Helper()
	root := t.TempDir()
	clones := map[string]string{
		"o/r#1":   makeClone(t, root, "r-gh-fix-1", "o/r"),
		"o/r#2":   makeClone(t, root, "r-gh-fix-2", "o/r"),
		"o/s#3":   makeClone(t, root, "s-gh-fix-3", "o/s"),
		"o/r_x#4": makeClone(t, root, "r_x-gh-fix-4", "o/r_x"),
	}
	work := map[string]workState{}
	reg, err := loadCloneRegistry(clonesPathFor(m.statePath()))
	if err != nil {
		t.Fatal(err)
	}
	for key, dir := range clones {
		work[key] = workState{Status: "paused", CheckoutDirectory: dir}
		if err := reg.record(cloneRecord{Path: dir, Job: key}); err != nil {
			t.Fatal(err)
		}
		m.transcripts.For(key).System("ran " + key)
	}
	if err := store.WriteJSON(m.statePath(), work); err != nil {
		t.Fatal(err)
	}
	return clones
}

func savedJobs(t *testing.T, m *Manager) map[string]json.RawMessage {
	t.Helper()
	raw, err := store.ReadJSON[map[string]json.RawMessage](m.statePath())
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestTargetDataCountsOnlyTheProjectsData(t *testing.T) {
	m := newTestManager(t)
	seedTargetData(t, m)
	got, err := m.TargetData("o/r")
	if err != nil {
		t.Fatal(err)
	}
	if want := (TargetData{Jobs: 2, Transcripts: 2, Clones: 2}); got != want {
		t.Fatalf("TargetData(o/r) = %+v, want %+v", got, want)
	}
}

func TestPurgeTargetDeletesOnlyTheProjectsData(t *testing.T) {
	m := newTestManager(t)
	clones := seedTargetData(t, m)
	if err := m.purgeTarget("o/r"); err != nil {
		t.Fatal(err)
	}
	jobs := savedJobs(t, m)
	for key, dir := range clones {
		_, kept := jobs[key]
		transcript := filepath.Join(m.transcripts.dir, transcriptDirName(key))
		want := key == "o/s#3" || key == "o/r_x#4"
		if kept != want || isDir(transcript) != want || isDir(dir) != want {
			t.Errorf("%s: record kept %t, transcript kept %t, clone kept %t; want %t", key, kept, isDir(transcript), isDir(dir), want)
		}
	}
	if got, _ := m.TargetData("o/r"); got != (TargetData{}) {
		t.Fatalf("o/r still has %+v after the purge", got)
	}
	// A purged job's transcript is not served from memory either.
	if events := m.transcripts.For("o/r#1").Events(0); len(events) != 0 {
		t.Fatalf("o/r#1 transcript = %+v, want none", events)
	}
}

func TestPurgeTargetRefusesAWatchedProject(t *testing.T) {
	m := newTestManager(t)
	clones := seedTargetData(t, m)
	m.applyConfig(ownedBy(m.cfg, "o/r"))
	if err := m.purgeTarget("o/r"); err == nil {
		t.Fatal("purged a project that is watched again")
	}
	if _, ok := savedJobs(t, m)["o/r#1"]; !ok || !isDir(clones["o/r#1"]) {
		t.Fatal("a refused purge deleted data")
	}
}

func TestPurgeNeverRemovesALeasedOrLiveClone(t *testing.T) {
	root := t.TempDir()
	statePath := filepath.Join(t.TempDir(), "state.json")
	leased := makeClone(t, root, "r-gh-fix-1", "o/r")
	live := makeClone(t, root, "r-gh-fix-2", "o/r")
	unused := makeClone(t, root, "r-gh-fix-3", "o/r")
	w := &Engine{Targets: []string{"o/s"}, StatePath: statePath, Out: &bytes.Buffer{}, Active: &activeAgents{}}
	w.SetTempDirs([]string{root})
	reg, err := w.cloneRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for i, dir := range []string{leased, live, unused} {
		if err := reg.record(cloneRecord{Path: dir, Job: "o/r#" + string(rune('1'+i))}); err != nil {
			t.Fatal(err)
		}
	}
	// The running engine is handing the first clone to one of its jobs and
	// an agent works in the second.
	w.clones.leased = map[string]string{cloneKey(leased): "o/s#9"}
	w.Active.add(Issue{Number: 8, Target: "o/s"}, live)

	w.removeUnusedClones(reg, func(rec cloneRecord) bool { return cloneOfTarget(rec, "o/r") })

	if !isDir(leased) || !isDir(live) {
		t.Fatal("removed a clone a job still uses")
	}
	if isDir(unused) {
		t.Fatal("kept the unused clone")
	}
}

func TestPurgeTargetWorkStateKeepsOtherProjects(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"o/r#1":{"status":"paused"},"o/r#2":{"status":"completed"},"o/s#3":{"status":"completed"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := purgeTargetWorkState(path, "o/r"); err != nil || n != 2 {
		t.Fatalf("purge = %d, %v; want 2", n, err)
	}
	if raw, _ := store.ReadJSON[map[string]json.RawMessage](path); len(raw) != 1 || raw["o/s#3"] == nil {
		t.Fatalf("state = %v, want only o/s#3", raw)
	}
}

func TestPurgeTargetInBackgroundDeletesTheProjectsData(t *testing.T) {
	m := newTestManager(t)
	recorder := recordLogs(t, m)
	clones := seedTargetData(t, m)
	m.PurgeTargetInBackground("o/r")
	want := "deleted o/r's data: 2 job record(s), 2 transcript(s), 2 clone(s)"
	waitForRecordedLog(t, recorder, want)
	if _, ok := savedJobs(t, m)["o/r#1"]; ok || isDir(clones["o/r#1"]) {
		t.Fatal("the background purge kept o/r#1's data")
	}
	if _, ok := savedJobs(t, m)["o/s#3"]; !ok || !isDir(clones["o/s#3"]) {
		t.Fatal("the background purge deleted another project's data")
	}
}

// TestShutdownWaitsForABackgroundPurge covers issue #2565: a purge still
// writing to the state directory after Shutdown broke its removal on Windows.
func TestShutdownWaitsForABackgroundPurge(t *testing.T) {
	m := newTestManager(t)
	seedTargetData(t, m)
	// The purge cannot start until the refresh lock is released, which is
	// after Shutdown has begun.
	m.refreshMu.Lock()
	m.PurgeTargetInBackground("o/r")
	time.AfterFunc(100*time.Millisecond, m.refreshMu.Unlock)
	m.Shutdown()

	reg, err := loadCloneRegistry(clonesPathFor(m.statePath()))
	if err != nil {
		t.Fatal(err)
	}
	if got := len(reg.list()); got != 2 {
		t.Fatalf("%d clones recorded after Shutdown, want the 2 of other projects", got)
	}
	if _, err := os.Stat(m.jobs.path); err != nil {
		t.Fatalf("the purged job store was not saved by Shutdown: %v", err)
	}

	ran := make(chan struct{})
	m.goBackground(func() { close(ran) })
	select {
	case <-ran:
		t.Fatal("background work started after Shutdown")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestPurgeTargetInBackgroundLogsAFailure(t *testing.T) {
	m := newTestManager(t)
	recorder := recordLogs(t, m)
	clones := seedTargetData(t, m)
	m.applyConfig(ownedBy(m.cfg, "o/r"))
	m.PurgeTargetInBackground("o/r")
	waitForRecordedLog(t, recorder, "could not delete o/r's data: o/r is watched again")
	if _, ok := savedJobs(t, m)["o/r#1"]; !ok || !isDir(clones["o/r#1"]) {
		t.Fatal("a failed background purge deleted data")
	}
}

// waitForRecordedLog waits for the projects component to log line.
func waitForRecordedLog(t *testing.T, recorder *logRecorder, line string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		recorder.mu.Lock()
		found := slices.Contains(recorder.records, [2]string{logComponent, line})
		records := slices.Clone(recorder.records)
		recorder.mu.Unlock()
		if found {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("never logged %q; logged %v", line, records)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPurgeTargetRefusesWhileTheEngineRunsTheProject(t *testing.T) {
	m := newTestManager(t)
	clones := seedTargetData(t, m)
	// The restart that drops o/r has not happened yet: the engine still
	// runs its jobs, and a refresh does not replace it.
	m.mu.Lock()
	m.stopped = true
	m.running = &engineRun{engine: &Engine{Targets: []string{"o/r"}, StatePath: m.statePath()}}
	m.mu.Unlock()
	err := m.purgeTarget("o/r")
	if err == nil || !strings.Contains(err.Error(), "the engine still runs o/r's jobs") {
		t.Fatalf("purgeTarget = %v, want the engine still runs o/r's jobs", err)
	}
	if _, ok := savedJobs(t, m)["o/r#1"]; !ok || !isDir(clones["o/r#1"]) {
		t.Fatal("a refused purge deleted data")
	}
}

func TestPurgeTargetUsesTheRunningEnginesClones(t *testing.T) {
	m := newTestManager(t)
	clones := seedTargetData(t, m)
	engine := &Engine{Targets: []string{"o/s"}, StatePath: m.statePath(), Out: &bytes.Buffer{}, Active: &activeAgents{}}
	unsaved := makeClone(t, t.TempDir(), "r-gh-fix-5", "o/r")
	reg, err := engine.cloneRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg.records[cloneKey(unsaved)] = cloneRecord{Path: unsaved, Job: "o/r#5"}
	m.mu.Lock()
	m.stopped = true
	m.running = &engineRun{engine: engine}
	m.mu.Unlock()

	got, err := m.TargetData("o/r")
	if err != nil {
		t.Fatal(err)
	}
	if want := (TargetData{Jobs: 2, Transcripts: 2, Clones: 3}); got != want {
		t.Fatalf("TargetData(o/r) = %+v, want %+v counting the engine's unsaved clone", got, want)
	}
	if err := m.purgeTarget("o/r"); err != nil {
		t.Fatal(err)
	}
	if isDir(unsaved) || isDir(clones["o/r#1"]) {
		t.Fatal("kept a clone of o/r the running engine recorded")
	}
	if !isDir(clones["o/s#3"]) {
		t.Fatal("removed another project's clone")
	}
}

func TestTargetDataReportsUnreadableState(t *testing.T) {
	t.Run("work state", func(t *testing.T) {
		m := newTestManager(t)
		if err := os.WriteFile(m.statePath(), []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := m.TargetData("o/r"); err == nil {
			t.Fatal("TargetData read a corrupt work state")
		}
	})
	t.Run("clone registry", func(t *testing.T) {
		m := newTestManager(t)
		seedTargetData(t, m)
		if err := os.WriteFile(clonesPathFor(m.statePath()), []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := m.TargetData("o/r")
		if err == nil {
			t.Fatal("TargetData read a corrupt clone registry")
		}
		if want := (TargetData{Jobs: 2, Transcripts: 2}); got != want {
			t.Fatalf("TargetData(o/r) = %+v, want the counts made before the error %+v", got, want)
		}
	})
}

func TestPurgeTargetStopsOnUnreadableState(t *testing.T) {
	t.Run("work state", func(t *testing.T) {
		m := newTestManager(t)
		if err := os.WriteFile(m.statePath(), []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		m.transcripts.For("o/r#1").System("ran o/r#1")
		if err := m.purgeTarget("o/r"); err == nil {
			t.Fatal("purgeTarget read a corrupt work state")
		}
		if len(m.transcripts.dirsOf("o/r")) != 1 {
			t.Fatal("a failed purge deleted transcripts")
		}
	})
	t.Run("clone registry", func(t *testing.T) {
		m := newTestManager(t)
		clones := seedTargetData(t, m)
		if err := os.WriteFile(clonesPathFor(m.statePath()), []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := m.purgeTarget("o/r"); err == nil {
			t.Fatal("purgeTarget read a corrupt clone registry")
		}
		if !isDir(clones["o/r#1"]) {
			t.Fatal("a failed purge removed a clone")
		}
	})
}

func TestPurgeTargetWorkStateWithNothingToDo(t *testing.T) {
	dir := t.TempDir()
	if n, err := purgeTargetWorkState("", "o/r"); err != nil || n != 0 {
		t.Fatalf("empty path: purge = %d, %v; want 0, nil", n, err)
	}
	missing := filepath.Join(dir, "missing.json")
	if n, err := purgeTargetWorkState(missing, "o/r"); err != nil || n != 0 {
		t.Fatalf("missing state: purge = %d, %v; want 0, nil", n, err)
	}
	if _, err := os.Stat(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing state was created: %v", err)
	}
	corrupt := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corrupt, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := purgeTargetWorkState(corrupt, "o/r"); err == nil || n != 0 {
		t.Fatalf("corrupt state: purge = %d, %v; want an error", n, err)
	}
	other := filepath.Join(dir, "other.json")
	content := []byte(`{"o/s#3": {"status": "completed"}}`)
	if err := os.WriteFile(other, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := purgeTargetWorkState(other, "o/r"); err != nil || n != 0 {
		t.Fatalf("no o/r records: purge = %d, %v; want 0, nil", n, err)
	}
	if got, _ := os.ReadFile(other); !bytes.Equal(got, content) {
		t.Fatalf("state without o/r records was rewritten: %s", got)
	}
}

func TestTranscriptStoreDirsOfAndPurgeGuards(t *testing.T) {
	var none *transcriptStore
	if dirs := none.dirsOf("o/r"); dirs != nil {
		t.Fatalf("nil store: dirsOf = %v", dirs)
	}
	if n := none.purge("o/r"); n != 0 {
		t.Fatalf("nil store: purge = %d", n)
	}
	memory := newTranscriptStore("")
	memory.For("o/r#1").System("ran o/r#1")
	if dirs := memory.dirsOf("o/r"); dirs != nil {
		t.Fatalf("in-memory store: dirsOf = %v", dirs)
	}
	if n := memory.purge("o/r"); n != 0 {
		t.Fatalf("in-memory store: purge = %d, want 0", n)
	}
	if events := memory.For("o/r#1").Events(0); len(events) != 0 {
		t.Fatalf("in-memory store kept o/r#1's transcript: %+v", events)
	}
	if dirs := newTranscriptStore(filepath.Join(t.TempDir(), "missing")).dirsOf("o/r"); dirs != nil {
		t.Fatalf("missing directory: dirsOf = %v", dirs)
	}

	root := t.TempDir()
	s := newTranscriptStore(root)
	job := filepath.Join(root, transcriptDirName("o/r#1"))
	prefix := transcriptDirName("o/r#") + "_"
	for _, dir := range []string{job, filepath.Join(root, prefix+"notes")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, prefix+"2"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if dirs := s.dirsOf("o/r"); !slices.Equal(dirs, []string{job}) {
		t.Fatalf("dirsOf = %v, want only %s", dirs, job)
	}
}
