package transcript

import (
	"encoding/json"
	"testing"
)

func TestOpencodeMapperLines(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []Event
	}{
		{name: "invalid JSON", line: `{"type":"text",`, want: nil},
		{name: "unknown type", line: `{"type":"step_start","part":{}}`, want: nil},
		{name: "blank text", line: `{"type":"text","part":{"text":"  \n"}}`, want: nil},
		{
			name: "reasoning",
			line: `{"type":"reasoning","part":{"text":"Thinking it over"}}`,
			want: []Event{{Kind: KindReasoning, Text: "Thinking it over"}},
		},
		{name: "blank reasoning", line: `{"type":"reasoning","part":{"text":" "}}`, want: nil},
		{
			name: "error with message",
			line: `{"type":"error","error":{"name":"APIError","data":{"message":"rate limited"}}}`,
			want: []Event{{Kind: KindSystem, Text: "rate limited", IsError: true}},
		},
		{
			name: "error with only a name",
			line: `{"type":"error","error":{"name":"ProviderAuthError"}}`,
			want: []Event{{Kind: KindSystem, Text: "ProviderAuthError", IsError: true}},
		},
		{
			name: "apply_patch without file metadata parses the patch",
			line: `{"type":"tool_use","part":{"tool":"apply_patch","callID":"c1","state":{"status":"completed","output":"ok",` +
				`"input":{"patchText":"*** Begin Patch\n*** Update File: a.go\n*** Move to: b.go\n-old\n+new\n*** End Patch"}}}}`,
			want: []Event{
				{Kind: KindFileChange, CallID: "c1", Name: "apply_patch", Path: "b.go", Status: "update", Diff: "-old\n+new"},
				{Kind: KindToolResult, CallID: "c1", Name: "apply_patch", Output: "ok"},
			},
		},
		{
			name: "write without diff renders the content as additions",
			line: `{"type":"tool_use","part":{"tool":"write","callID":"c2","state":{"status":"completed","output":"",` +
				`"input":{"filePath":"new.txt","content":"one\ntwo\n"}}}}`,
			want: []Event{
				{Kind: KindFileChange, CallID: "c2", Name: "write", Path: "new.txt", Diff: "+one\n+two"},
				{Kind: KindToolResult, CallID: "c2", Name: "write"},
			},
		},
		{
			name: "edit with a metadata diff keeps it",
			line: `{"type":"tool_use","part":{"tool":"edit","callID":"c3","state":{"status":"completed",` +
				`"input":{"filePath":"x.go","oldString":"a","newString":"b"},"metadata":{"diff":"@@ -1 +1 @@"}}}}`,
			want: []Event{
				{Kind: KindFileChange, CallID: "c3", Name: "edit", Path: "x.go", Diff: "@@ -1 +1 @@"},
				{Kind: KindToolResult, CallID: "c3", Name: "edit"},
			},
		},
		{
			name: "failed tool reports its error as output",
			line: `{"type":"tool_use","part":{"tool":"webfetch","callID":"c4","state":{"status":"error","error":"timeout","input":{"url":"u"}}}}`,
			want: []Event{
				{Kind: KindToolCall, CallID: "c4", Name: "webfetch", Input: map[string]any{"url": "u"}},
				{Kind: KindToolResult, CallID: "c4", Name: "webfetch", Output: "timeout", IsError: true},
			},
		},
		{
			name: "bash with a nonzero exit fails",
			line: `{"type":"tool_use","part":{"tool":"bash","callID":"c5","state":{"status":"completed","output":"boom",` +
				`"input":{"command":"false"},"metadata":{"exit":2}}}}`,
			want: []Event{
				{Kind: KindCommand, CallID: "c5", Name: "bash", Command: "false", Status: "running"},
				{Kind: KindCommand, CallID: "c5", Name: "bash", Command: "false", Output: "boom", IsError: true, ExitCode: intPtr(2), Status: "done"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertEvents(t, opencodeMapper{}.Map([]byte(tt.line)), tt.want)
		})
	}
}

func TestClineMapperLines(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []Event
	}{
		{name: "invalid JSON", line: `not json`, want: nil},
		{name: "non-agent event", line: `{"type":"status","message":"hi"}`, want: nil},
		{
			name: "editor insert_line",
			line: `{"type":"agent_event","event":{"type":"content_start","contentType":"tool","toolCallId":"t1","toolName":"editor",` +
				`"input":{"path":"a.txt","insert_line":3,"new_text":"x\ny"}}}`,
			want: []Event{{Kind: KindFileChange, CallID: "t1", Name: "editor", Path: "a.txt", Diff: "@@ +3 @@\n+x\n+y"}},
		},
		{
			name: "editor replacement",
			line: `{"type":"agent_event","event":{"type":"content_start","contentType":"tool","toolCallId":"t2","toolName":"editor",` +
				`"input":{"path":"a.txt","old_text":"a","new_text":"b"}}}`,
			want: []Event{{Kind: KindFileChange, CallID: "t2", Name: "editor", Path: "a.txt", Diff: "@@\n-a\n+b"}},
		},
		{
			name: "apply_patch without file headers stays a tool call",
			line: `{"type":"agent_event","event":{"type":"content_start","contentType":"tool","toolCallId":"t3","toolName":"apply_patch",` +
				`"input":{"input":"nothing here"}}}`,
			want: []Event{{Kind: KindToolCall, CallID: "t3", Name: "apply_patch", Input: map[string]any{"input": "nothing here"}}},
		},
		{
			name: "done with an error reason and no text",
			line: `{"type":"agent_event","event":{"type":"done","reason":"aborted","usage":{"inputTokens":1}}}`,
			want: []Event{
				{Kind: KindUsage, Usage: &Usage{InputTokens: 1}},
				{Kind: KindSystem, Text: "aborted", IsError: true},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertEvents(t, (&clineMapper{}).Map([]byte(tt.line)), tt.want)
		})
	}
}

func TestClineCommandResultCompletesCommand(t *testing.T) {
	events := mapLines(&clineMapper{},
		`{"type":"agent_event","event":{"type":"content_start","contentType":"tool","toolCallId":"r1","toolName":"run_commands",`+
			`"input":{"commands":{"executable":"go","args":["test","./...",7]}}}}`,
		`{"type":"agent_event","event":{"type":"content_end","contentType":"tool","toolCallId":"r1","toolName":"run_commands",`+
			`"output":{"result":"FAIL","success":false}}}`,
		// The call is forgotten once completed, so a stray second result is a
		// plain tool result.
		`{"type":"agent_event","event":{"type":"content_end","contentType":"tool","toolCallId":"r1","toolName":"run_commands","output":"late"}}`,
	)
	assertEvents(t, events, []Event{
		{Kind: KindCommand, CallID: "r1", Name: "run_commands", Command: "go test ./...", Status: "running"},
		{Kind: KindCommand, CallID: "r1", Name: "run_commands", Output: "FAIL", IsError: true, ExitCode: intPtr(1), Status: "done"},
		{Kind: KindToolResult, CallID: "r1", Name: "run_commands", Output: "late"},
	})
}

func TestClineCommands(t *testing.T) {
	tests := []struct {
		name string
		raw  any
		want string
	}{
		{name: "single string", raw: "ls -la", want: "ls -la"},
		{name: "list of strings", raw: []any{"cd x", "make"}, want: "cd x\nmake"},
		{name: "object with command", raw: map[string]any{"command": "git", "args": []any{"status", "--short"}}, want: "git status --short"},
		{name: "object with executable", raw: map[string]any{"executable": "npm", "args": []any{"test"}}, want: "npm test"},
		{name: "object without args", raw: []any{map[string]any{"command": "pwd"}}, want: "pwd"},
		{name: "mixed list skips unknown items", raw: []any{"echo a", 42.0, map[string]any{"executable": "true"}}, want: "echo a\ntrue"},
		{name: "nil", raw: nil, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := clineCommands(tt.raw); got != tt.want {
				t.Errorf("clineCommands(%#v) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestClineToolOutput(t *testing.T) {
	tests := []struct {
		name       string
		raw        string
		wantText   string
		wantFailed bool
	}{
		{name: "empty", raw: ``, wantText: ""},
		{name: "plain string", raw: `"all good"`, wantText: "all good"},
		{name: "raw non-JSON", raw: `oops not json`, wantText: "oops not json"},
		{name: "object without record fields", raw: `{"other":1}`, wantText: `{"other":1}`},
		{name: "number", raw: `42`, wantText: "42"},
		{name: "successful record", raw: `{"result":"done","success":true}`, wantText: "done"},
		{name: "non-string result", raw: `{"result":{"files":2}}`, wantText: `{"files":2}`},
		{name: "error only", raw: `{"error":"denied"}`, wantText: "denied", wantFailed: true},
		{
			name:       "list with an error",
			raw:        `[{"query":"a","result":"one","success":true},{"query":"b","result":"two","error":"bad","success":false}]`,
			wantText:   "one\ntwo\nbad",
			wantFailed: true,
		},
		{name: "unsuccessful without error", raw: `[{"result":"partial","success":false}]`, wantText: "partial", wantFailed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, failed := clineToolOutput(json.RawMessage(tt.raw))
			if text != tt.wantText || failed != tt.wantFailed {
				t.Errorf("clineToolOutput(%s) = (%q, %v), want (%q, %v)", tt.raw, text, failed, tt.wantText, tt.wantFailed)
			}
		})
	}
}

func TestPatchFileChanges(t *testing.T) {
	patch := "*** Begin Patch\n" +
		"*** Add File: new.txt\n+hello\n" +
		"*** Update File: old.go\n*** Move to: moved.go\n@@\n-a\n+b\n" +
		"*** Delete File: gone.txt\n" +
		"*** End Patch"
	assertEvents(t, patchFileChanges("p1", "apply_patch", patch), []Event{
		{Kind: KindFileChange, CallID: "p1", Name: "apply_patch", Path: "new.txt", Status: "add", Diff: "+hello"},
		{Kind: KindFileChange, CallID: "p1", Name: "apply_patch", Path: "moved.go", Status: "update", Diff: "@@\n-a\n+b"},
		{Kind: KindFileChange, CallID: "p1", Name: "apply_patch", Path: "gone.txt", Status: "delete"},
	})
	// A move before any file header and text outside a file are ignored.
	assertEvents(t, patchFileChanges("p2", "apply_patch", "*** Move to: x\nstray"), nil)
}
