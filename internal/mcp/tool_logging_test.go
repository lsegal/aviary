package mcp

import (
	"math"
	"strings"
	"testing"

	"github.com/lsegal/aviary/internal/testenv"
)

func TestRedactedJSONRedactsAuthSetValue(t *testing.T) {
	got := redactedJSON(map[string]any{
		"name":  "openai:default",
		"value": "sk-test-secret",
	})
	if got != `{"name":"openai:default","value":"[REDACTED]"}` && got != `{"value":"[REDACTED]","name":"openai:default"}` {
		t.Fatalf("expected auth value to be redacted, got %s", got)
	}
}

func TestRedactedJSONRedactsOAuthCode(t *testing.T) {
	got := redactedJSON(map[string]any{
		"code": "oauth-code",
	})
	if got != `{"code":"[REDACTED]"}` {
		t.Fatalf("expected oauth code to be redacted, got %s", got)
	}
}

func TestLogToolCallSkipsProjectsTools(t *testing.T) {
	buf := testenv.CaptureLogs(t, nil)

	logToolCall("inprocess", "project_check", map[string]any{"target": "lsegal/aviary"})
	logToolCall("http", "project_status", nil)
	if got := buf.String(); got != "" {
		t.Fatalf("expected no log line for projects tools, got %q", got)
	}

	logToolCall("inprocess", "task_list", nil)
	if !strings.Contains(buf.String(), "mcp: tool call") {
		t.Fatalf("expected a log line for other tools, got %q", buf.String())
	}
}

func TestRedactedJSONFallsBackToFormattingWhenMarshalFails(t *testing.T) {
	// redactValue passes floats through unchanged, and json.Marshal rejects
	// NaN and infinities, so redactedJSON must fall back to %v formatting.
	got := redactedJSON(map[string]any{"ratio": math.NaN(), "token": "secret"})
	if got != "map[ratio:NaN token:[REDACTED]]" {
		t.Fatalf("expected %%v fallback with redaction, got %q", got)
	}
	if got := redactedJSON(math.Inf(1)); got != "+Inf" {
		t.Fatalf("expected +Inf fallback, got %q", got)
	}
}

func TestRedactValueFormatsUnmarshalableValues(t *testing.T) {
	type withChan struct {
		Name string
		Ch   chan int
	}
	got := redactValue("", withChan{Name: "job"})
	if got != "{job <nil>}" {
		t.Fatalf("expected %%v fallback for a value json cannot marshal, got %#v", got)
	}
	if got := redactValue("token", withChan{Name: "job"}); got != "[REDACTED]" {
		t.Fatalf("expected sensitive key to be redacted before marshaling, got %#v", got)
	}
}

func TestRedactValueRedactsNestedStructFields(t *testing.T) {
	type creds struct {
		User     string `json:"user"`
		Password string `json:"password"`
	}
	got := redactedJSON(creds{User: "me", Password: "hunter2"})
	if got != `{"password":"[REDACTED]","user":"me"}` {
		t.Fatalf("expected struct fields to be redacted after round-trip, got %s", got)
	}
}
