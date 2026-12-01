package clidefs

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/lsegal/aviary/internal/transcript"
)

func TestJSONLResultEventDecidesTheTurnOutcome(t *testing.T) {
	output := Output{Format: FormatJSONL, JSONL: &JSONL{
		Type: "event.type", Text: "event.text",
		Result: &JSONLResult{Event: "done", Status: "event.reason", Success: []string{"completed"}},
	}}
	if err := definitionWithOutput(output).Validate(); err != nil {
		t.Fatalf("result block was rejected: %v", err)
	}
	for _, test := range []struct {
		line string
		want transcript.TurnOutcome
	}{
		{`{"event":{"type":"done","reason":"completed"}}`, transcript.TurnSucceeded},
		{`{"event":{"type":"done"}}`, transcript.TurnSucceeded},
		{`{"event":{"type":"done","reason":"aborted"}}`, transcript.TurnFailed},
		{`{"event":{"type":"content_end","text":"done"}}`, transcript.TurnUnfinished},
		{`{"type":"result","subtype":"success"}`, transcript.TurnUnfinished},
		{`not json`, transcript.TurnUnfinished},
	} {
		if got := output.TurnResult([]byte(test.line)); got != test.want {
			t.Fatalf("TurnResult(%s) = %v, want %v", test.line, got, test.want)
		}
	}
}

func TestOutputWithoutResultBlockUsesItsTranscriptFormat(t *testing.T) {
	output := Output{Format: FormatStreamJSON}
	if got := output.TurnResult([]byte(`{"type":"result","subtype":"success"}`)); got != transcript.TurnSucceeded {
		t.Fatalf("TurnResult = %v, want Claude's result to succeed", got)
	}
	jsonl := Output{Format: FormatJSONL, JSONL: &JSONL{Type: "type", Text: "text"}}
	if got := jsonl.TurnResult([]byte(`{"type":"result"}`)); got != transcript.TurnUnfinished {
		t.Fatalf("TurnResult = %v, want a JSONL stream without a result block to never finish", got)
	}
}

// TestBuiltinJSONLDefinitionsDeclareTheirFinalResult checks each bundled
// JSONL agent against the final result event its CLI really emits (#1141).
func TestBuiltinJSONLDefinitionsDeclareTheirFinalResult(t *testing.T) {
	for _, test := range []struct {
		name, success, failure, unfinished string
	}{
		{
			"cline",
			`{"type":"agent_event","event":{"type":"done","reason":"completed","text":"Completed"}}`,
			`{"type":"agent_event","event":{"type":"done","reason":"max_iterations"}}`,
			`{"type":"agent_event","event":{"type":"iteration_end","iteration":5}}`,
		},
		{
			"muse",
			`{"record_type":"event","payload_type":"run.terminal.completed","payload":{"terminal":"completed"}}`,
			`{"record_type":"event","payload_type":"run.terminal.failed","payload":{"terminal":"failed"}}`,
			`{"record_type":"event","payload_type":"assistant.message.delta","payload":{"text":"hi"}}`,
		},
		{
			"opencode",
			`{"type":"step_finish","part":{"reason":"stop"}}`,
			`{"type":"step_finish","part":{"reason":"tool-calls"}}`,
			`{"type":"text","part":{"text":"done"}}`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			definition, ok := MustBuiltin().Lookup(test.name)
			if !ok {
				t.Fatalf("no built-in definition for %q", test.name)
			}
			output := definition.Output
			if got := output.TurnResult([]byte(test.success)); got != transcript.TurnSucceeded {
				t.Fatalf("final result %s = %v, want success", test.success, got)
			}
			if got := output.TurnResult([]byte(test.failure)); got == transcript.TurnSucceeded {
				t.Fatalf("%s counted as a successful final result", test.failure)
			}
			if got := output.TurnResult([]byte(test.unfinished)); got != transcript.TurnUnfinished {
				t.Fatalf("%s = %v, want it not to end the turn", test.unfinished, got)
			}
		})
	}
}

func TestLookupJSONLWalksFieldPaths(t *testing.T) {
	var event any
	if err := json.Unmarshal([]byte(`{
		"type": "message",
		"empty": null,
		"count": 3,
		"message": {"role": "assistant", "meta": {"id": "m1"}},
		"content": [
			{"type": "text", "text": "first"},
			"not an object",
			{"type": "tool_use"},
			{"type": "text", "text": "last", "parts": [{"text": "a"}, {"text": "b"}]}
		],
		"scalar": "not an array"
	}`), &event); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path string
		want []any
	}{
		{"type", []any{"message"}},
		{"count", []any{float64(3)}},
		{"message.role", []any{"assistant"}},
		{"message.meta.id", []any{"m1"}},
		{"content[].text", []any{"first", "last"}},
		{"content[].parts[].text", []any{"a", "b"}},
		{"missing", nil},
		{"empty", nil},
		{"message.missing.deeper", nil},
		{"type.nested", nil},
		{"scalar[]", nil},
		{"scalar[].text", nil},
		{"content[].missing", nil},
	} {
		if got := LookupJSONL(event, test.path); !reflect.DeepEqual(got, test.want) {
			t.Errorf("LookupJSONL(%q) = %#v, want %#v", test.path, got, test.want)
		}
	}

	whole := LookupJSONL(event, "")
	if len(whole) != 1 || !reflect.DeepEqual(whole[0], event) {
		t.Fatalf("LookupJSONL with an empty path = %#v, want the event itself", whole)
	}
	if got := LookupJSONL("plain string", "type"); got != nil {
		t.Fatalf("LookupJSONL on a non-object = %#v, want nil", got)
	}
	if got := LookupJSONL(nil, "type"); got != nil {
		t.Fatalf("LookupJSONL on nil = %#v, want nil", got)
	}
}

func TestJSONLStringsKeepsOnlyNonEmptyTrimmedStrings(t *testing.T) {
	var event any
	if err := json.Unmarshal([]byte(`{"items":[{"v":"  one  "},{"v":"   "},{"v":2},{"v":"two"},{"v":true}]}`), &event); err != nil {
		t.Fatal(err)
	}
	if got, want := jsonlStrings(event, "items[].v"), []string{"one", "two"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("jsonlStrings = %#v, want %#v", got, want)
	}
}

func TestJSONLResultUsesTheFirstStatusValue(t *testing.T) {
	output := Output{Format: FormatJSONL, JSONL: &JSONL{
		Type:   "type",
		Result: &JSONLResult{Event: "done", Status: "steps[].status", Success: []string{"ok"}},
	}}
	for _, test := range []struct {
		line string
		want transcript.TurnOutcome
	}{
		{`{"type":"done","steps":[{"status":"ok"},{"status":"failed"}]}`, transcript.TurnSucceeded},
		{`{"type":"done","steps":[{"status":"failed"},{"status":"ok"}]}`, transcript.TurnFailed},
		{`{"type":"done","steps":[{"status":" ok "}]}`, transcript.TurnSucceeded},
		{`{"type":"done","steps":[{"status":"   "}]}`, transcript.TurnSucceeded},
		{`{"type":"done","steps":"not an array"}`, transcript.TurnSucceeded},
		{`{"type":["done"]}`, transcript.TurnUnfinished},
		{``, transcript.TurnUnfinished},
	} {
		if got := output.TurnResult([]byte(test.line)); got != test.want {
			t.Errorf("TurnResult(%s) = %v, want %v", test.line, got, test.want)
		}
	}
}
