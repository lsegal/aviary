package fakemodel

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// post sends a chat request with messages and returns the status and body.
func post(ctx context.Context, t *testing.T, url string, messages ...Message) (int, string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"messages": messages})
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/v1/chat/completions", strings.NewReader(string(body)))
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close() //nolint:errcheck
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(data)
}

// deltas decodes the choice deltas and finish reasons of an SSE stream.
func deltas(t *testing.T, stream string) ([]map[string]any, []any) {
	t.Helper()
	require.True(t, strings.HasSuffix(stream, "data: [DONE]\n\n"), stream)
	var out []map[string]any
	var finishes []any
	for _, frame := range strings.Split(strings.TrimSuffix(stream, "data: [DONE]\n\n"), "\n\n") {
		if frame == "" {
			continue
		}
		var chunk struct {
			Object  string `json:"object"`
			Choices []struct {
				Delta        map[string]any `json:"delta"`
				FinishReason any            `json:"finish_reason"`
			} `json:"choices"`
		}
		require.NoError(t, json.Unmarshal([]byte(strings.TrimPrefix(frame, "data: ")), &chunk))
		assert.Equal(t, "chat.completion.chunk", chunk.Object)
		out = append(out, chunk.Choices[0].Delta)
		finishes = append(finishes, chunk.Choices[0].FinishReason)
	}
	return out, finishes
}

func TestReplyStreamsEachPartAndRecordsRequests(t *testing.T) {
	m := New(Reply("hello ", "world"))
	url := m.Serve(t)

	status, body := post(context.Background(), t, url, Message{Role: "user", Content: "hi"})
	assert.Equal(t, http.StatusOK, status)
	ds, finishes := deltas(t, body)
	assert.Equal(t, []map[string]any{
		{"role": "assistant", "content": "hello "}, {"content": "world"}, {},
	}, ds)
	assert.Equal(t, []any{nil, nil, "stop"}, finishes)

	require.Len(t, m.Bodies(), 1)
	assert.Contains(t, m.Bodies()[0], `"hi"`)
	assert.Equal(t, []string{"hi"}, m.Prompts())
	assert.Equal(t, "hi", m.LastPrompt())
}

func TestEchoRepliesWithTheUserWords(t *testing.T) {
	m := New(Echo("pong: "))
	url := m.Serve(t)
	assert.Empty(t, m.LastPrompt())

	_, body := post(context.Background(), t, url,
		Message{Role: "user", Content: "first"},
		Message{Role: "assistant", Content: "ok"},
		Message{Role: "user", Content: []any{
			map[string]any{"type": "text", "text": "[now] (private, source=web) <user> "},
			map[string]any{"type": "text", "text": "hello"},
			map[string]any{"type": "image_url"},
		}},
	)
	ds, _ := deltas(t, body)
	assert.Equal(t, "pong: hello", ds[0]["content"])
}

func TestCallToolCallsThenRepliesWithTheResult(t *testing.T) {
	m := New(nil)
	m.SetScript(CallTool("file_read", map[string]any{"path": "a.txt"}))
	url := m.Serve(t)

	_, body := post(context.Background(), t, url, Message{Role: "user", Content: "read it"})
	ds, finishes := deltas(t, body)
	calls := ds[0]["tool_calls"].([]any)
	require.Len(t, calls, 1)
	call := calls[0].(map[string]any)
	assert.Equal(t, "call_1", call["id"])
	assert.Equal(t, map[string]any{"name": "file_read", "arguments": `{"path":"a.txt"}`}, call["function"])
	assert.Equal(t, "tool_calls", finishes[1])

	_, body = post(context.Background(), t, url,
		Message{Role: "user", Content: "read it"},
		Message{Role: "tool", Content: "contents"},
	)
	ds, _ = deltas(t, body)
	assert.Equal(t, "contents", ds[0]["content"])
}

func TestFailAnswersWithAnOpenAIError(t *testing.T) {
	m := New(Reply("unused"))
	url := m.Serve(t)
	m.Fail(http.StatusTooManyRequests, "quota exhausted")

	status, body := post(context.Background(), t, url, Message{Role: "user", Content: "hi"})
	assert.Equal(t, http.StatusTooManyRequests, status)
	assert.JSONEq(t, `{"error":{"message":"quota exhausted","type":"invalid_request_error"}}`, body)

	m.Respond()
	status, _ = post(context.Background(), t, url, Message{Role: "user", Content: "hi"})
	assert.Equal(t, http.StatusOK, status)
	assert.Len(t, m.Requests(), 2, "failed requests are recorded too")
}

func TestBlockHoldsUntilReleaseOrCancel(t *testing.T) {
	m := New(Reply("done"))
	url := m.Serve(t)
	m.Block()

	got := make(chan string, 1)
	go func() {
		_, body := post(context.Background(), t, url, Message{Role: "user", Content: "hi"})
		got <- body
	}()
	m.WaitStarted(t, 10*time.Second)
	select {
	case <-got:
		t.Fatal("a blocked request was answered before release")
	case <-time.After(50 * time.Millisecond):
	}
	m.Release()
	ds, _ := deltas(t, <-got)
	assert.Equal(t, "done", ds[0]["content"])

	ctx, cancel := context.WithCancel(context.Background())
	canceled := make(chan struct{})
	go func() {
		defer close(canceled)
		post(ctx, t, url, Message{Role: "user", Content: "again"})
	}()
	<-m.Started()
	cancel()
	<-canceled
}

func TestUserWordsAndContentText(t *testing.T) {
	assert.Equal(t, "hello", UserWords("[t] (private, source=web) <user> hello "))
	assert.Equal(t, "plain", UserWords(" plain "))
	assert.Equal(t, "ab", ContentText([]any{map[string]any{"text": "a"}, "x", map[string]any{"text": "b"}}))
	assert.Empty(t, ContentText(42))
	assert.Equal(t, "s", Message{Content: "s"}.Text())
}

func TestDelayStreamsPartsOneAtATime(t *testing.T) {
	m := New(func(Request) Response {
		return Response{Text: []string{"first", "second"}, Delay: time.Hour}
	})
	url := m.Serve(t)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("{}"))
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close() //nolint:errcheck

	buf := make([]byte, 1024)
	n, err := resp.Body.Read(buf)
	require.NoError(t, err)
	assert.Contains(t, string(buf[:n]), "first", "the first part arrives before the delay")
	assert.NotContains(t, string(buf[:n]), "second")

	// Canceling the request ends the stream, or the server could not close.
	cancel()
	_, err = io.ReadAll(resp.Body)
	require.ErrorIs(t, err, context.Canceled)
}
