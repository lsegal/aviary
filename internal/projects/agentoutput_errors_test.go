package projects

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/transcript"
)

var errAgentOutputSink = errors.New("sink closed")

// A failure writing the decoded output stops the write, so the agent's runner
// sees the broken pipe rather than losing output silently.
func TestJSONLOutputWriterReturnsOutputErrors(t *testing.T) {
	sink := runnerCovFailingWriter{err: errAgentOutputSink}

	w := newJSONLOutputWriter(sink, museJSONL)
	if n, err := io.WriteString(w, "plain banner\n"); !errors.Is(err, errAgentOutputSink) || n != 0 {
		t.Fatalf("Write = (%d, %v), want (0, %v)", n, err, errAgentOutputSink)
	}

	w = newJSONLOutputWriter(sink, museJSONL)
	if _, err := io.WriteString(w, "partial tail"); err != nil {
		t.Fatalf("Write without a newline = %v, want nil", err)
	}
	if err := w.Flush(); !errors.Is(err, errAgentOutputSink) {
		t.Fatalf("Flush = %v, want %v", err, errAgentOutputSink)
	}
}

// A banner arriving mid-message ends the buffered message first; when that
// write fails the banner is not written either.
func TestJSONLOutputWriterDeltaBannerReturnsFlushError(t *testing.T) {
	sink := runnerCovFailingWriter{match: "half a", err: errAgentOutputSink}
	var tail bytes.Buffer
	w := newJSONLOutputWriter(io.MultiWriter(sink, &tail), deltaJSONL)
	if _, err := io.WriteString(w, `{"event":"message","delta":{"text":"half a sentence"}}`+"\n"); err != nil {
		t.Fatalf("buffered delta = %v, want nil", err)
	}
	if _, err := io.WriteString(w, "warning: banner\n"); !errors.Is(err, errAgentOutputSink) {
		t.Fatalf("banner write = %v, want %v", err, errAgentOutputSink)
	}
	if tail.Len() != 0 {
		t.Fatalf("output after failed flush = %q, want nothing", tail.String())
	}
}

// An empty path names nothing, whatever the event holds.
func TestJSONLPathHelpersIgnoreEmptyPaths(t *testing.T) {
	event := map[string]any{"": "value", "text": "value"}
	if got := jsonlStrings(event, ""); got != nil {
		t.Fatalf("jsonlStrings(empty path) = %q, want nil", got)
	}
	if got := jsonlFragments(event, ""); got != nil {
		t.Fatalf("jsonlFragments(empty path) = %q, want nil", got)
	}
	if got := jsonlFragments(event, "text"); len(got) != 1 || got[0] != "value" {
		t.Fatalf("jsonlFragments(text) = %q, want [value]", got)
	}
}

// A JSONL definition with no text path renders only the tool calls it names.
func TestJSONLOutputWriterWithoutTextPathRendersToolCalls(t *testing.T) {
	var output bytes.Buffer
	w := newJSONLOutputWriter(&output, clidefs.JSONL{ToolName: "tool.name", ToolInput: "tool.input"})
	line := `{"text":"never shown","tool":{"name":"Bash","input":{"command":"ls"}}}` + "\n"
	if _, err := io.WriteString(w, line); err != nil {
		t.Fatal(err)
	}
	if got, want := output.String(), "Running: ls\n"; got != want {
		t.Fatalf("decoded stream = %q, want %q", got, want)
	}
}

// Codex announces its thread id first, which the codex definition captures
// as the run's session id.
func TestCodexOutputWriterPrintsTheThreadID(t *testing.T) {
	var output bytes.Buffer
	w := newTranscriptOutputWriter(&output, transcript.FormatCodexJSON)
	if _, err := io.WriteString(w, `{"type":"thread.started","thread_id":"0199-abc"}`+"\n"+`{"type":"thread.started"}`+"\n"); err != nil {
		t.Fatal(err)
	}
	if got, want := output.String(), "session id: 0199-abc\n"; got != want {
		t.Fatalf("decoded stream = %q, want %q", got, want)
	}
}

// The transcript writer reports a failed write of the message a mapper held
// back, both before a banner and at the end of the stream.
func TestTranscriptOutputWriterReturnsOutputErrors(t *testing.T) {
	sink := runnerCovFailingWriter{err: errAgentOutputSink}
	delta := `{"type":"message","role":"assistant","content":"held back","delta":true}` + "\n"

	w := newTranscriptOutputWriter(sink, transcript.FormatGeminiJSON)
	if _, err := io.WriteString(w, delta); err != nil {
		t.Fatalf("buffered delta = %v, want nil", err)
	}
	if _, err := io.WriteString(w, "banner\n"); !errors.Is(err, errAgentOutputSink) {
		t.Fatalf("banner write = %v, want %v", err, errAgentOutputSink)
	}

	w = newTranscriptOutputWriter(sink, transcript.FormatGeminiJSON)
	if _, err := io.WriteString(w, "partial tail"); err != nil {
		t.Fatalf("Write without a newline = %v, want nil", err)
	}
	if err := w.Flush(); !errors.Is(err, errAgentOutputSink) {
		t.Fatalf("Flush = %v, want %v", err, errAgentOutputSink)
	}
}
