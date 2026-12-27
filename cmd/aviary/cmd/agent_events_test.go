package cmd

import (
	"strings"
	"testing"

	"github.com/lsegal/aviary/internal/mcp"
)

// Text fragments join into one message per stretch between tool events, the
// done marker ends the run without being printed, and the tool's own error
// result is printed only when no error event carried it.
func TestAgentEventWriterJoinsTextIntoMessages(t *testing.T) {
	var out strings.Builder
	w := &agentEventWriter{out: &out}
	for _, message := range []string{
		`{"type":"text","text":"Reading "}`,
		`{"type":"text","text":"the file.\n"}`,
		`{"type":"tool_call","id":"call_1","name":"file_read","input":{"path":"a"}}`,
		`{"type":"tool_result","id":"call_1","name":"file_read","output":"hi"}`,
		`{"type":"text","text":"It says hi."}`,
		`not json`,
	} {
		if w.progress(message) {
			t.Fatalf("%s reported as the last message", message)
		}
	}
	if !w.progress(`{"type":"done"}`) {
		t.Fatal("done was not reported as the last message")
	}
	if w.finish("Reading the file.\nIt says hi.", false) {
		t.Fatal("a successful run reported as failed")
	}
	want := `{"type":"message","text":"Reading the file."}
{"type":"tool_call","id":"call_1","name":"file_read","input":{"path":"a"}}
{"type":"tool_result","id":"call_1","name":"file_read","output":"hi"}
{"type":"message","text":"It says hi."}
`
	if out.String() != want {
		t.Fatalf("output =\n%s\nwant\n%s", out.String(), want)
	}
}

// A server that streams no events still yields the reply, or the error, from
// the tool's result.
func TestAgentEventWriterFallsBackToTheResult(t *testing.T) {
	var out strings.Builder
	if (&agentEventWriter{out: &out}).finish("hello", false) {
		t.Fatal("a successful result reported as failed")
	}
	if !(&agentEventWriter{out: &out}).finish("agent \"x\" not found", true) {
		t.Fatal("an error result not reported as failed")
	}
	errored := &agentEventWriter{out: &out}
	errored.progress(`{"type":"error","text":"boom"}`)
	if !errored.finish("boom", true) {
		t.Fatal("a streamed error not reported as failed")
	}
	want := `{"type":"message","text":"hello"}
{"type":"error","text":"agent \"x\" not found"}
{"type":"error","text":"boom"}
`
	if out.String() != want {
		t.Fatalf("output =\n%s\nwant\n%s", out.String(), want)
	}
}

// An event that cannot be marshaled prints nothing, but still counts as the
// run's message or error, so finish neither repeats the result nor reports
// an errored run as successful.
func TestAgentEventWriterSkipsUnmarshalableEvents(t *testing.T) {
	var out strings.Builder
	w := &agentEventWriter{out: &out}
	w.write(mcp.AgentRunEvent{Type: "message", Input: map[string]any{"ch": make(chan int)}})
	w.write(mcp.AgentRunEvent{Type: "error", Input: map[string]any{"fn": func() {
		// Empty on purpose: encoding/json cannot marshal a func value.
	}}})
	if !w.messages || !w.errors {
		t.Fatalf("messages = %v, errors = %v; want both true", w.messages, w.errors)
	}
	if !w.finish("boom", true) {
		t.Fatal("a run with an error event not reported as failed")
	}
	if out.String() != "" {
		t.Fatalf("output = %q, want nothing", out.String())
	}
}
