package llm

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// scriptedProvider replays a fixed event sequence, or fails Stream outright.
type scriptedProvider struct {
	events    []Event
	streamErr error
	got       Request
}

func (p *scriptedProvider) Stream(_ context.Context, req Request) (<-chan Event, error) {
	p.got = req
	if p.streamErr != nil {
		return nil, p.streamErr
	}
	ch := make(chan Event, len(p.events))
	for _, ev := range p.events {
		ch <- ev
	}
	close(ch)
	return ch, nil
}

func TestEstimateTokensTable(t *testing.T) {
	tests := []struct {
		name string
		text string
		want int
	}{
		{"empty", "", 0},
		{"whitespace only rounds up to one", " \t\n ", 1},
		{"single word", "hello", 1},
		{"ten words", "one two three four five six seven eight nine ten", 13},
		{"multi-line parts", "first part\n\nsecond part\tthird", 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EstimateTokens(tt.text); got != tt.want {
				t.Fatalf("EstimateTokens(%q) = %d; want %d", tt.text, got, tt.want)
			}
		})
	}
}

func TestModelInputBudgetFamilyFallbacks(t *testing.T) {
	tests := []struct {
		model string
		want  int
	}{
		{"test/gpt-5-custom", 128000},
		{"test/GPT-6-custom", 128000},
		{"test/gpt-4o-custom", 32768},
		{"test/gpt-4-custom", 32768},
		{"test/gpt-3.5-custom", 4096},
		{"test/gpt-3-custom", 4096},
		{"test/claude-custom", 131072},
		{"test/Gemini-custom", 65536},
		{"test/llama-custom", 16000},
		{"", 16000},
	}
	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			if got := ModelInputBudget(tt.model); got != tt.want {
				t.Fatalf("ModelInputBudget(%q) = %d; want %d", tt.model, got, tt.want)
			}
		})
	}
}

func TestCompactToTokenBudgetNonPositiveBudgetIsNoop(t *testing.T) {
	req := Request{System: "sys", Messages: []Message{{Role: RoleUser, Content: strings.Repeat("word ", 500)}}}
	for _, budget := range []int{0, -5} {
		got := CompactToTokenBudget(req, budget)
		if len(got.Messages) != 1 || got.Messages[0].Content != req.Messages[0].Content || got.System != req.System {
			t.Fatalf("budget %d: request changed: %+v", budget, got)
		}
	}
}

func TestKeepTrailingTokensClampsAndCuts(t *testing.T) {
	// A non-positive budget is clamped to one token: the input is capped at
	// four characters and then cut back to its last whole word.
	if got := keepTrailingTokens("ab cd ef", 0); got != "ef" {
		t.Fatalf("keepTrailingTokens(..., 0) = %q; want %q", got, "ef")
	}
	// Within budget the input is returned unchanged.
	if got := keepTrailingTokens("alpha beta", 10); got != "alpha beta" {
		t.Fatalf("keepTrailingTokens within budget = %q", got)
	}
	// Leading whitespace beyond the kept words never appears in the result.
	got := keepTrailingTokens("a b c d e f g h", 4)
	if EstimateTokens(got) > 4 || !strings.HasSuffix(got, "h") || strings.HasPrefix(got, " ") {
		t.Fatalf("keepTrailingTokens(..., 4) = %q", got)
	}
}

func TestSummarizeMessagesEarlyReturns(t *testing.T) {
	msgs := []Message{{Role: RoleUser, Content: "hi"}}
	if got, err := SummarizeMessages(context.Background(), nil, "m", msgs); got != "" || err != nil {
		t.Fatalf("nil provider: got %q, %v", got, err)
	}
	p := &scriptedProvider{}
	if got, err := SummarizeMessages(context.Background(), p, "m", nil); got != "" || err != nil {
		t.Fatalf("no messages: got %q, %v", got, err)
	}
	if p.got.Model != "" {
		t.Fatalf("provider should not be called without messages")
	}
}

func TestSummarizeMessagesStreamError(t *testing.T) {
	want := errors.New("stream refused")
	p := &scriptedProvider{streamErr: want}
	got, err := SummarizeMessages(context.Background(), p, "test/model", []Message{{Role: RoleUser, Content: "hi"}})
	if !errors.Is(err, want) || got != "" {
		t.Fatalf("got %q, %v; want empty, %v", got, err, want)
	}
}

func TestSummarizeMessagesErrorEvent(t *testing.T) {
	want := errors.New("model failed")
	p := &scriptedProvider{events: []Event{
		{Type: EventTypeText, Text: "partial"},
		{Type: EventTypeError, Error: want},
		{Type: EventTypeText, Text: "ignored"},
	}}
	got, err := SummarizeMessages(context.Background(), p, "test/model", []Message{{Role: RoleUser, Content: "hi"}})
	if !errors.Is(err, want) || got != "" {
		t.Fatalf("got %q, %v; want empty, %v", got, err, want)
	}
}

func TestSummarizeMessagesClosedWithoutDone(t *testing.T) {
	p := &scriptedProvider{events: []Event{
		{Type: EventTypeText, Text: "  - fact one\n"},
		{Type: EventTypeText, Text: "- fact two  "},
	}}
	msgs := []Message{
		{Role: RoleUser, Content: "what is up"},
		{Role: RoleAssistant, Content: "not much"},
	}
	got, err := SummarizeMessages(context.Background(), p, "test/model", msgs)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "- fact one\n- fact two" {
		t.Fatalf("summary = %q", got)
	}
	if p.got.Model != "test/model" || !p.got.Stream || len(p.got.Messages) != 1 || p.got.Messages[0].Role != RoleUser {
		t.Fatalf("unexpected request: %+v", p.got)
	}
	prompt := p.got.Messages[0].Content
	for _, want := range []string{"user: what is up\n", "assistant: not much\n"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q: %q", want, prompt)
		}
	}
}
