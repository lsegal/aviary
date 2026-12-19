package cliagent

import (
	"reflect"
	"testing"

	"github.com/lsegal/aviary/internal/transcript"
)

func recordTranslator() (*toolTranslator, *[]Event) {
	var events []Event
	tr := newToolTranslator(func(e Event) { events = append(events, e) }, func(string) bool { return false })
	return tr, &events
}

// TestToolTranslator_PlanEvents checks a named plan event (a checklist tool
// such as TodoWrite) is reported as a tool that its result completes, and an
// unnamed one (Codex's own running plan) is not reported at all (#3086).
func TestToolTranslator_PlanEvents(t *testing.T) {
	tr, events := recordTranslator()
	input := map[string]any{"todos": []any{map[string]any{"content": "Write tests"}}}
	tr.translate([]transcript.Event{
		{Kind: transcript.KindPlan, CallID: "p1", Name: "TodoWrite", Input: input},
		{Kind: transcript.KindToolResult, CallID: "p1", Output: "ok"},
		{Kind: transcript.KindPlan, CallID: "p2", Items: []transcript.PlanItem{{Text: "step", Status: "pending"}}},
	})
	want := []Event{
		{Type: EventToolStart, Tool: &ToolEvent{ID: "p1", Name: "TodoWrite", Args: input}},
		{Type: EventToolResult, Tool: &ToolEvent{ID: "p1", Name: "TodoWrite", Args: input, Result: "ok"}},
	}
	if !reflect.DeepEqual(*events, want) {
		t.Fatalf("events = %+v, want %+v", *events, want)
	}
	if len(tr.pending) != 0 {
		t.Errorf("pending = %v, want none", tr.pending)
	}
}

// TestToolTranslator_NamedFileChange checks a Claude edit tool's file change
// starts the tool with its path and diff, and the tool result completes it.
func TestToolTranslator_NamedFileChange(t *testing.T) {
	tr, events := recordTranslator()
	tr.translate([]transcript.Event{
		{Kind: transcript.KindFileChange, CallID: "e1", Name: "Edit", Path: "a.go", Diff: "-x\n+y"},
	})
	args := map[string]any{"file_path": "a.go", "diff": "-x\n+y"}
	wantStart := Event{Type: EventToolStart, Tool: &ToolEvent{ID: "e1", Name: "Edit", Args: args}}
	if len(*events) != 1 || !reflect.DeepEqual((*events)[0], wantStart) {
		t.Fatalf("events = %+v, want only %+v", *events, wantStart)
	}
	tr.translate([]transcript.Event{{Kind: transcript.KindToolResult, CallID: "e1", Output: "updated"}})
	wantDone := Event{Type: EventToolResult, Tool: &ToolEvent{ID: "e1", Name: "Edit", Args: args, Result: "updated"}}
	if len(*events) != 2 || !reflect.DeepEqual((*events)[1], wantDone) {
		t.Fatalf("events = %+v, want result %+v", *events, wantDone)
	}
}

// TestToolTranslator_EmptyErrorOutput checks an errored tool result with no
// output still reports the tool as failed.
func TestToolTranslator_EmptyErrorOutput(t *testing.T) {
	tr, events := recordTranslator()
	tr.refusalNote = "note"
	tr.translate([]transcript.Event{
		{Kind: transcript.KindToolCall, CallID: "1", Name: "Bash"},
		{Kind: transcript.KindToolResult, CallID: "1", IsError: true},
	})
	if len(*events) != 2 {
		t.Fatalf("events = %+v, want start and result", *events)
	}
	done := (*events)[1]
	if done.Type != EventToolResult || done.Tool.Error != "failed" || done.Tool.Result != "" {
		t.Errorf("result = %+v, want Error \"failed\" and no Result", done.Tool)
	}
}
