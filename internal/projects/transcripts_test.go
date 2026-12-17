package projects

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/transcript"
)

// TestBuiltinDefinitionsHaveTranscriptMappers covers #390: a run's recorder is
// built from the definition's transcript format, so the shipped opencode and
// cline definitions record structured transcripts like claude and codex do,
// and so do the gemini (#388) and muse (#397) definitions. The in-process aviary definition
// records core's events directly (#435).
func TestBuiltinDefinitionsHaveTranscriptMappers(t *testing.T) {
	for _, name := range []string{"claude", "codex", "opencode", "cline", "gemini", "muse"} {
		if transcript.NewMapper(builtinDefinition(t, name).Output.TranscriptFormat()) == nil {
			t.Errorf("%s runs record no structured transcript", name)
		}
	}
}

func TestCommandRunnerRecordsJobUsage(t *testing.T) {
	binary, _ := writeFakeAgent(t, `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls"}}]}}
{"type":"result","total_cost_usd":0.25,"usage":{"input_tokens":10,"output_tokens":4,"cache_read_input_tokens":30,"cache_creation_input_tokens":2}}`, 0)
	var records []domain.UsageRecord
	runner := CommandRunner{
		Agent: "claude/opus", ClaudeBinary: binary, Repo: "o/r",
		Transcripts: newTranscriptStore(""),
		RecordUsage: func(rec domain.UsageRecord) { records = append(records, rec) },
	}
	session := AgentSession{ID: "session-7", Agent: "claude/opus", Resume: true}
	if err := runner.RunSession(context.Background(), Issue{Number: 7, Target: "o/r", Title: "Fix the parser"}, session, ignoreSessionUpdate); err != nil {
		t.Fatalf("RunSession() error = %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("usage records = %+v, want one per run", records)
	}
	got := records[0]
	got.Timestamp = time.Time{}
	want := domain.UsageRecord{
		SessionID: "o/r#7", AgentID: UsageAgentID, Model: "claude/opus", Provider: "claude",
		InputTokens: 10, OutputTokens: 4, CacheReadTokens: 30, CacheWriteTokens: 2, ToolCalls: 1, CostUSD: 0.25,
		// The job's issue names its session in Usage, even once the job is
		// cleared.
		SessionName: "Fix the parser", SessionKind: domain.UsageKindJob, SessionOwner: "o/r#7",
	}
	if got != want {
		t.Fatalf("usage record = %+v, want %+v", got, want)
	}
}

func TestJobUsageNameFallsBackToIssueKey(t *testing.T) {
	if got := jobUsageName(Issue{Number: 3, Target: "o/r"}); got != "o/r#3" {
		t.Fatalf("jobUsageName() = %q, want the issue key", got)
	}
}

// TestTranscriptStoreForFallsBackToMemory covers a store whose transcript
// directory cannot be created: For still returns a working in-memory log.
func TestTranscriptStoreForFallsBackToMemory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	store := newTranscriptStore(file)
	log := store.For("o/r#1")
	if log == nil {
		t.Fatal("For() = nil, want an in-memory transcript")
	}
	log.System("kept in memory")
	if got := log.Events(10); len(got) != 1 || got[0].Text != "kept in memory" {
		t.Fatalf("Events() = %+v, want the recorded event", got)
	}
	if store.For("o/r#1") != log {
		t.Fatal("For() opened the transcript again, want the same log")
	}
	if info, err := os.Stat(file); err != nil || info.IsDir() {
		t.Fatalf("store dir changed: info=%v err=%v", info, err)
	}
}

func TestTranscriptStoreNilAndEmptyKey(t *testing.T) {
	var nilStore *transcriptStore
	if nilStore.For("o/r#1") != nil || nilStore.Lookup("o/r#1") != nil {
		t.Fatal("nil store returned a transcript")
	}
	if got := nilStore.Latest("o/r#1", 5); got == nil || len(got) != 0 {
		t.Fatalf("nil store Latest() = %#v, want an empty non-nil slice", got)
	}
	nilStore.remove("o/r#1")

	store := newTranscriptStore("")
	if store.For("") != nil || store.Lookup("") != nil {
		t.Fatal("empty key returned a transcript")
	}
	if got := store.Latest("", 5); got == nil || len(got) != 0 {
		t.Fatalf("empty key Latest() = %#v, want an empty non-nil slice", got)
	}
	store.For("o/r#1").System("kept")
	store.remove("")
	if got := store.Latest("o/r#1", 5); len(got) != 1 {
		t.Fatalf("remove(\"\") dropped another transcript: Latest() = %+v", got)
	}
}

// TestTranscriptStoreLookupOpensStoredTranscript covers Lookup opening a
// transcript stored by an earlier run, and remove deleting it.
func TestTranscriptStoreLookupOpensStoredTranscript(t *testing.T) {
	dir := t.TempDir()
	earlier := newTranscriptStore(dir)
	earlier.For("o/r#2").System("from an earlier run")

	store := newTranscriptStore(dir)
	log := store.Lookup("o/r#2")
	if log == nil {
		t.Fatal("Lookup() = nil, want the stored transcript")
	}
	if got := log.Events(10); len(got) != 1 || got[0].Text != "from an earlier run" {
		t.Fatalf("Lookup() events = %+v, want the stored event", got)
	}
	if store.For("o/r#2") != log {
		t.Fatal("For() after Lookup() returned a different log")
	}

	store.remove("o/r#2")
	if _, err := os.Stat(filepath.Join(dir, transcriptDirName("o/r#2"))); !os.IsNotExist(err) {
		t.Fatalf("stored transcript after remove: err = %v, want not exist", err)
	}
}

// TestTranscriptStoreLatestBoundsTails covers the cache of stored tails being
// cleared once it holds maxTails entries.
func TestTranscriptStoreLatestBoundsTails(t *testing.T) {
	dir := t.TempDir()
	newTranscriptStore(dir).For("o/r#3").System("stored")

	store := newTranscriptStore(dir)
	for i := range maxTails {
		store.tails[fmt.Sprintf("o/r#%d", 1000+i)] = transcriptTail{limit: 1, events: []transcript.Event{}}
	}
	got := store.Latest("o/r#3", 5)
	if len(got) != 1 || got[0].Text != "stored" {
		t.Fatalf("Latest() = %+v, want the stored event", got)
	}
	if len(store.tails) != 1 {
		t.Fatalf("tails = %d entries, want the full cache cleared to the new one", len(store.tails))
	}
	if _, ok := store.tails["o/r#3"]; !ok {
		t.Fatal("tails lack the transcript Latest just read")
	}
	if store.logs["o/r#3"] != nil {
		t.Fatal("Latest() opened the transcript, want it read from disk only")
	}
	if again := store.Latest("o/r#3", 5); len(again) != 1 || &again[0] != &got[0] {
		t.Fatalf("second Latest() = %+v, want the cached tail", again)
	}
}
