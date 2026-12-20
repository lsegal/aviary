package transcript

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestStoredVersion(t *testing.T) {
	if got := StoredVersion(""); got != (Version{}) {
		t.Fatalf("StoredVersion(\"\") = %+v, want zero", got)
	}
	dir := t.TempDir()
	if got := StoredVersion(dir); got != (Version{}) {
		t.Fatalf("version without an events file = %+v, want zero", got)
	}

	log, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	log.System("first")
	first := StoredVersion(dir)
	info, err := os.Stat(filepath.Join(dir, eventsFile))
	if err != nil {
		t.Fatal(err)
	}
	if first.size != info.Size() || !first.modified.Equal(info.ModTime()) || first.size == 0 {
		t.Fatalf("version = %+v, want size %d modified %v", first, info.Size(), info.ModTime())
	}

	log.System("second")
	if second := StoredVersion(dir); second == first || second.size <= first.size {
		t.Fatalf("version after another event = %+v, want it to grow past %+v", second, first)
	}
}

func TestOpenReportsAnUnreadableEventsFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, eventsFile)
	// A link to itself can never be opened, and the error is not ErrNotExist.
	if err := os.Symlink(path, path); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	log, err := Open(dir)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Open = %v, %v; want an error other than ErrNotExist", log, err)
	}
}

func TestCompactLeavesAMissingFileAlone(t *testing.T) {
	lowerFileLimits(t, 64, 64)
	dir := t.TempDir()
	log, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, eventsFile)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	log.sizes[eventsFile] = 1000
	log.compact(eventsFile)
	if log.sizes[eventsFile] != 1000 {
		t.Fatalf("size = %d, want it unchanged when the file cannot be read", log.sizes[eventsFile])
	}
	if _, err := os.Stat(path + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp file stat = %v, want none written", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("events file stat = %v, want it still missing", err)
	}
}

func TestCompactKeepsTheFileWhenReplacingItFails(t *testing.T) {
	lowerFileLimits(t, 512, 512)
	saved := renameFile
	renameFile = func(string, string) error { return errors.New("rename refused") }
	t.Cleanup(func() { renameFile = saved })

	dir := t.TempDir()
	log, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 50 {
		log.System(fmt.Sprintf("event %03d", i))
	}
	path := filepath.Join(dir, eventsFile)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() <= fileLimits[eventsFile] {
		t.Fatalf("events file = %d bytes, want it left past the %d limit", info.Size(), fileLimits[eventsFile])
	}
	if log.sizes[eventsFile] != info.Size() {
		t.Fatalf("tracked size = %d, want the file's %d", log.sizes[eventsFile], info.Size())
	}
	if _, err := os.Stat(path + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp file stat = %v, want it removed", err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Events(0); len(got) != 50 || got[0].Text != "event 000" {
		t.Fatalf("reopened events = %d, want all 50 kept", len(got))
	}
}

func TestRecorderCountsEveryToolEventWithoutACallID(t *testing.T) {
	log, _ := Open("")
	recorder := log.Recorder(nil)
	recorder.mu.Lock()
	recorder.add([]Event{
		{Kind: KindToolCall, Name: "read"},
		{Kind: KindCommand, Command: "ls"},
		{Kind: KindFileChange, CallID: "edit"},
		{Kind: KindFileChange, CallID: "edit"},
	})
	recorder.mu.Unlock()
	if _, tools := recorder.Usage(); tools != 3 {
		t.Fatalf("tools = %d, want each event without a call ID counted plus one for the shared ID", tools)
	}
	if got := log.Events(0); len(got) != 4 {
		t.Fatalf("events = %d, want all 4 recorded", len(got))
	}
}
