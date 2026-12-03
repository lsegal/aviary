package transcript

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// textMapper turns every line into one assistant text event.
type textMapper struct{}

func (textMapper) Map(line []byte) []Event {
	return []Event{{Kind: KindMessage, Text: string(line)}}
}

func TestNilLogAndRecorderAreSafe(t *testing.T) {
	var log *Log
	log.Add(Event{Kind: KindSystem, Text: "dropped"})
	if events := log.Events(0); events == nil || len(events) != 0 {
		t.Fatalf("nil log events = %#v, want an empty slice", events)
	}
	if raw := log.Raw(0); raw != "" {
		t.Fatalf("nil log raw = %q", raw)
	}

	var recorder *Recorder
	recorder.Flush()
	recorder.Exited(true, "gone")
	if usage, tools := recorder.Usage(); usage != (Usage{}) || tools != 0 {
		t.Fatalf("nil recorder usage = %+v, %d", usage, tools)
	}
	if n, err := recorder.Write([]byte("abc")); n != 3 || err != nil {
		t.Fatalf("nil recorder write = %d, %v", n, err)
	}
}

func TestRecorderWithoutMapperOnlyKeepsRaw(t *testing.T) {
	log, _ := Open("")
	recorder := log.Recorder(nil)
	_, _ = recorder.Write([]byte("partial line"))
	recorder.Flush()
	if events := log.Events(0); len(events) != 0 {
		t.Fatalf("events = %+v, want none without a mapper", events)
	}
	if raw := log.Raw(0); raw != "partial line" {
		t.Fatalf("raw = %q", raw)
	}
}

func TestRecorderUsageWithoutUsageEvents(t *testing.T) {
	log, _ := Open("")
	recorder := log.Recorder(textMapper{})
	_, _ = recorder.Write([]byte("hello\nworld\nunterminated"))
	if got := kinds(log.Events(0)); got != "message,message" {
		t.Fatalf("events before flush = %s", got)
	}
	recorder.Flush()
	events := log.Events(0)
	if len(events) != 3 || events[2].Text != "unterminated" {
		t.Fatalf("events after flush = %+v", events)
	}
	if usage, tools := recorder.Usage(); usage != (Usage{}) || tools != 0 {
		t.Fatalf("usage = %+v, tools = %d, want zero", usage, tools)
	}
}

func TestEventsAndRawHonorLimits(t *testing.T) {
	log, _ := Open("")
	log.System("one")
	log.System("two")
	log.System("three")
	got := log.Events(2)
	if len(got) != 2 || got[0].Text != "two" || got[1].Text != "three" {
		t.Fatalf("Events(2) = %+v", got)
	}
	// The returned slice is a copy.
	got[0].Text = "changed"
	if log.Events(0)[1].Text != "two" {
		t.Fatal("Events returned the log's own slice")
	}
	if all := log.Events(10); len(all) != 3 {
		t.Fatalf("Events(10) = %d events, want 3", len(all))
	}

	_, _ = log.Recorder(nil).Write([]byte("abcdef"))
	if raw := log.Raw(3); raw != "def" {
		t.Fatalf("Raw(3) = %q", raw)
	}
	if raw := log.Raw(100); raw != "abcdef" {
		t.Fatalf("Raw(100) = %q", raw)
	}
}

func TestInMemoryLogKeepsNewestEvents(t *testing.T) {
	log, _ := Open("")
	for i := range maxEvents + 5 {
		log.System(fmt.Sprintf("event %d", i))
	}
	events := log.Events(0)
	if len(events) != maxEvents {
		t.Fatalf("events = %d, want %d", len(events), maxEvents)
	}
	if events[0].Text != "event 5" || events[len(events)-1].Text != fmt.Sprintf("event %d", maxEvents+4) {
		t.Fatalf("kept events %q..%q", events[0].Text, events[len(events)-1].Text)
	}
}

func TestInMemoryLogKeepsNewestRawBytes(t *testing.T) {
	log, _ := Open("")
	recorder := log.Recorder(nil)
	_, _ = recorder.Write(bytes.Repeat([]byte("a"), maxRawBytes))
	_, _ = recorder.Write([]byte("0123456789"))
	raw := log.Raw(0)
	if len(raw) != maxRawBytes || !strings.HasSuffix(raw, "aaa0123456789") {
		t.Fatalf("raw = %d bytes ending %q", len(raw), raw[max(0, len(raw)-16):])
	}
}

func TestOpenLoadsTailOfStoredTranscript(t *testing.T) {
	dir := t.TempDir()
	var events bytes.Buffer
	events.WriteString("not json\n")
	for i := range maxEvents + 3 {
		data, err := json.Marshal(Event{Kind: KindSystem, Text: fmt.Sprintf("stored %d", i)})
		if err != nil {
			t.Fatal(err)
		}
		events.Write(append(data, '\n'))
	}
	if err := os.WriteFile(filepath.Join(dir, eventsFile), events.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	raw := append(bytes.Repeat([]byte("x"), maxRawBytes), []byte("newest")...)
	if err := os.WriteFile(filepath.Join(dir, rawFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	log, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	loaded := log.Events(0)
	if len(loaded) != maxEvents || loaded[0].Text != "stored 3" || loaded[len(loaded)-1].Text != fmt.Sprintf("stored %d", maxEvents+2) {
		t.Fatalf("loaded %d events, %q..%q", len(loaded), loaded[0].Text, loaded[len(loaded)-1].Text)
	}
	if got := log.Raw(0); len(got) != maxRawBytes || !strings.HasSuffix(got, "xnewest") {
		t.Fatalf("raw = %d bytes ending %q", len(got), got[max(0, len(got)-16):])
	}
}

func TestOpenFailsWhenDirIsAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if log, err := Open(path); err == nil || log != nil {
		t.Fatalf("Open(file) = %v, %v, want an error", log, err)
	}
}

func TestOpenFailsWhenEventsFileIsADirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, eventsFile), 0o750); err != nil {
		t.Fatal(err)
	}
	// Opening a directory succeeds on Unix and fails on Windows; either way
	// Open must not load anything from it.
	log, err := Open(dir)
	if err == nil && len(log.Events(0)) != 0 {
		t.Fatalf("events = %+v, want none", log.Events(0))
	}
}

func TestReadTailReportsMissingFile(t *testing.T) {
	if _, err := readTail(filepath.Join(t.TempDir(), "missing"), 10); !os.IsNotExist(err) {
		t.Fatalf("readTail(missing) err = %v, want not-exist", err)
	}
}

func TestCompactLeavesFileWhenRewriteFails(t *testing.T) {
	lowerFileLimits(t, 4096, 64)
	dir := t.TempDir()
	path := filepath.Join(dir, rawFile)
	original := []byte(strings.Repeat("old line\n", 20))
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	// A non-empty directory where compact writes its temporary file makes
	// the rewrite fail, and survives compact's cleanup.
	if err := os.MkdirAll(filepath.Join(path+".tmp", "keep"), 0o750); err != nil {
		t.Fatal(err)
	}
	log, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, path); !bytes.Equal(got, original) {
		t.Fatalf("raw file = %q, want it untouched", got)
	}
	// Later appends keep working, still uncompacted.
	_, _ = log.Recorder(nil).Write([]byte("new\n"))
	if got := mustRead(t, path); !bytes.HasSuffix(got, []byte("old line\nnew\n")) || len(got) != len(original)+4 {
		t.Fatalf("raw file after append = %q", got)
	}
}

func TestAppendSkipsUnwritableStore(t *testing.T) {
	dir := t.TempDir()
	log, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, rawFile), 0o750); err != nil {
		t.Fatal(err)
	}
	_, _ = log.Recorder(nil).Write([]byte("kept in memory"))
	if got := log.Raw(0); got != "kept in memory" {
		t.Fatalf("raw = %q", got)
	}
	if info, err := os.Stat(filepath.Join(dir, rawFile)); err != nil || !info.IsDir() {
		t.Fatalf("raw path = %v, %v, want the directory left alone", info, err)
	}
}
