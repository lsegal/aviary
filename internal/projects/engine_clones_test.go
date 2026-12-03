package projects

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// corruptRegistryEngine returns an engine whose clone registry cannot be
// loaded.
func corruptRegistryEngine(t *testing.T) (*Engine, *bytes.Buffer) {
	t.Helper()
	statePath := filepath.Join(t.TempDir(), ".aviary.json")
	if err := os.WriteFile(clonesPathFor(statePath), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	w := &Engine{Targets: []string{"o/r"}, StatePath: statePath, Out: &logs, Active: &activeAgents{}}
	w.SetTempDirs([]string{t.TempDir()})
	return w, &logs
}

func TestCloneOperationsWithAnUnreadableRegistry(t *testing.T) {
	w, logs := corruptRegistryEngine(t)
	dir := makeClone(t, w.TempDirs()[0], "r-gh-fix-1", "o/r")

	w.recordClone("o/r#1", "o/r", Issue{Number: 1, Target: "o/r"}, dir)
	if out := logs.String(); !strings.Contains(out, "issue #1 could not record clone "+dir) {
		t.Fatalf("record logs = %q, want the registry error", out)
	}
	if got := w.leaseReusableClone("o/r#2", "o/r"); got != "" {
		t.Fatalf("lease = %q, want no clone without a registry", got)
	}
	if _, err := w.ListClones(context.Background()); err == nil {
		t.Fatal("listed clones from an unreadable registry")
	}
	if _, err := w.ClearClones(context.Background()); err == nil {
		t.Fatal("cleared clones from an unreadable registry")
	}

	logs.Reset()
	w.reapClones()
	if out := logs.String(); !strings.Contains(out, "could not reap clones:") {
		t.Fatalf("reap logs = %q, want the registry error", out)
	}

	var released []string
	w.clones.released = func(key string) { released = append(released, key) }
	w.releaseJobClone("o/r#1", dir)
	if len(released) != 1 || released[0] != "o/r#1" {
		t.Fatalf("released = %v, want the job reported once", released)
	}
	if !isDir(dir) {
		t.Fatal("a clone was removed without a readable registry")
	}
}

func TestRecordCloneReportsOutsideCheckoutsAndSaveErrors(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), ".aviary.json")
	var logs bytes.Buffer
	w := &Engine{Targets: []string{"o/r"}, StatePath: statePath, Out: &logs, Active: &activeAgents{}}
	w.SetTempDirs([]string{t.TempDir()})
	outside := makeClone(t, t.TempDir(), "r-gh-fix-3", "o/r")

	// Load the registry before its file's path turns into a directory, so
	// only saving fails.
	if _, err := w.cloneRegistry(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(clonesPathFor(statePath), "blocked"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.recordClone("o/r#3", "o/r", Issue{Number: 3, Target: "o/r"}, outside)

	out := logs.String()
	if !strings.Contains(out, "issue #3 checkout "+outside+" is outside the configured temp directories") {
		t.Fatalf("logs = %q, want the outside-checkout warning", out)
	}
	if !strings.Contains(out, "issue #3 could not save clone record:") {
		t.Fatalf("logs = %q, want the save error", out)
	}
	reg, _ := w.cloneRegistry()
	if rec, ok := reg.get(outside); !ok || rec.Job != "o/r#3" {
		t.Fatalf("record = %+v, %t; want the clone kept in memory for its job", rec, ok)
	}
}

func TestReapClonesSkipsOverlappingSweepsAndUnreadableWorkState(t *testing.T) {
	root := t.TempDir()
	statePath := filepath.Join(t.TempDir(), ".aviary.json")
	var logs bytes.Buffer
	w := &Engine{Targets: []string{"o/r"}, StatePath: statePath, Out: &logs, Active: &activeAgents{}}
	w.SetTempDirs([]string{root})
	dir := makeClone(t, root, "r-gh-fix-4", "o/r")
	w.recordClone("o/r#4", "o/r", Issue{Number: 4, Target: "o/r"}, dir)

	// A sweep already in progress is not overlapped.
	w.clones.reaping.Store(true)
	w.reapClones()
	if !isDir(dir) || logs.Len() != 0 {
		t.Fatalf("an overlapping sweep ran: removed = %t, logs = %q", !isDir(dir), logs.String())
	}
	w.clones.reaping.Store(false)

	if err := os.WriteFile(statePath, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.reapClones()
	if !isDir(dir) {
		t.Fatal("the reaper removed a clone without reading the work state")
	}
	if out := logs.String(); !strings.Contains(out, "could not reap clones: "+errWorkStateUnreadable.Error()) {
		t.Fatalf("logs = %q, want the unreadable work state reported", out)
	}
	if w.clones.reaping.Load() {
		t.Fatal("the reaper stayed marked as running after returning")
	}
}

func TestRemoveCloneIfUnusedKeepsUnknownAndUnclassifiableClones(t *testing.T) {
	root := t.TempDir()
	statePath := filepath.Join(t.TempDir(), ".aviary.json")
	w := &Engine{Targets: []string{"o/r"}, StatePath: statePath, Out: &bytes.Buffer{}, Active: &activeAgents{}}
	w.SetTempDirs([]string{root})
	dir := makeClone(t, root, "r-gh-fix-5", "o/r")
	reg, err := w.cloneRegistry()
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := w.removeCloneIfUnused(reg, dir); ok || !isDir(dir) {
		t.Fatal("removed a clone the registry does not record")
	}

	if err := reg.record(cloneRecord{Path: dir, Job: "o/r#5", Issue: 5}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.removeCloneIfUnused(reg, dir); ok || !isDir(dir) {
		t.Fatal("removed a clone without reading the work state")
	}
	if _, ok := reg.get(dir); !ok {
		t.Fatal("dropped the record of a clone that was kept")
	}
}

func TestPrepareReusedCloneDefaultsToRealGit(t *testing.T) {
	// Not a git checkout, so the real git the engine falls back to fails.
	dir := t.TempDir()
	w := &Engine{Out: &bytes.Buffer{}}
	if err := w.prepareReusedClone(context.Background(), dir); err == nil {
		t.Fatal("prepared a directory that is not a git checkout")
	}
}
