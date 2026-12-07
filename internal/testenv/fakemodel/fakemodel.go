// Package fakemodel is a scripted OpenAI-compatible chat-completions endpoint
// for tests. It streams replies and tool calls as chat.completion.chunk
// server-sent events, can fail or block each request, and records every
// request it receives.
package fakemodel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Message is one chat message of a request.
type Message struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

// Text is the message's text, whether its content is a string or parts.
func (m Message) Text() string { return ContentText(m.Content) }

// Request is a chat request the model received.
type Request struct {
	// Body is the raw request body.
	Body     string
	Messages []Message
}

// LastUserText is the text of the request's last user message.
func (r Request) LastUserText() string {
	text := ""
	for _, msg := range r.Messages {
		if msg.Role == "user" {
			text = msg.Text()
		}
	}
	return text
}

// ToolResult is the text of the last tool result after the request's last
// user message, and whether there is one.
func (r Request) ToolResult() (string, bool) {
	result, ok := "", false
	for _, msg := range r.Messages {
		switch msg.Role {
		case "user":
			result, ok = "", false
		case "tool":
			result, ok = msg.Text(), true
		}
	}
	return result, ok
}

// ToolCall is a function call the model makes.
type ToolCall struct {
	Name string
	Args any
}

// Response is what the model streams for a request: tool calls when there
// are any, otherwise text, one delta per element. Delay is the pause before
// each text delta after the first; a canceled request ends the stream.
type Response struct {
	Text      []string
	Delay     time.Duration
	ToolCalls []ToolCall
}

// Script computes the model's response to a request.
type Script func(Request) Response

// Reply is a script that streams parts as text deltas for every request.
func Reply(parts ...string) Script {
	return func(Request) Response { return Response{Text: parts} }
}

// Echo is a script that replies with prefix followed by the user's own words
// in the last user message.
func Echo(prefix string) Script {
	return func(r Request) Response {
		return Response{Text: []string{prefix + UserWords(r.LastUserText())}}
	}
}

// CallTool is a script that answers each user turn by calling name with
// args, then replies with the tool's result once it arrives.
func CallTool(name string, args any) Script {
	return func(r Request) Response {
		if result, ok := r.ToolResult(); ok {
			return Response{Text: []string{result}}
		}
		return Response{ToolCalls: []ToolCall{{Name: name, Args: args}}}
	}
}

type mode int

const (
	modeRespond mode = iota
	modeFail
	modeBlock
)

// Model is a scripted chat-completions endpoint. Its zero value is not
// usable; create one with New.
type Model struct {
	mu       sync.Mutex
	script   Script
	mode     mode
	status   int
	failure  string
	requests []Request
	release  chan struct{}
	released bool
	started  chan struct{}
}

// New returns a model that answers every request with script.
func New(script Script) *Model {
	return &Model{script: script, release: make(chan struct{}), started: make(chan struct{}, 1)}
}

// Serve starts an HTTP server for m and returns its URL; the chat endpoint
// is under its /v1 path. The server stops, after every blocked request is
// released, when the test ends.
func (m *Model) Serve(t testing.TB) string {
	t.Helper()
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	// Runs before srv.Close, so a blocked handler cannot hang it.
	t.Cleanup(m.Close)
	return srv.URL
}

// SetScript replaces the script and answers requests with it again.
func (m *Model) SetScript(script Script) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.script, m.mode = script, modeRespond
}

// Respond answers requests with the script again after Fail or Block.
func (m *Model) Respond() { m.setMode(modeRespond) }

// Block holds every request until Release, Close, or the request is
// canceled, then answers it with the script.
func (m *Model) Block() { m.setMode(modeBlock) }

// Fail answers every request with status and an OpenAI-style error body
// carrying message.
func (m *Model) Fail(status int, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mode, m.status, m.failure = modeFail, status, message
}

func (m *Model) setMode(md mode) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mode = md
}

// Release answers every blocked request and blocks new ones afresh.
func (m *Model) Release() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.released {
		close(m.release)
	}
	m.release, m.released = make(chan struct{}), false
}

// Close answers every blocked request and stops blocking for good.
func (m *Model) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.released {
		close(m.release)
		m.released = true
	}
}

// Started receives when a request starts blocking.
func (m *Model) Started() <-chan struct{} { return m.started }

// WaitStarted fails the test unless a request starts blocking within
// timeout.
func (m *Model) WaitStarted(t testing.TB, timeout time.Duration) {
	t.Helper()
	select {
	case <-m.started:
	case <-time.After(timeout):
		t.Fatal("the run never reached the model")
	}
}

// Requests returns every request received so far.
func (m *Model) Requests() []Request {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Request(nil), m.requests...)
}

// Bodies returns the raw body of every request received so far.
func (m *Model) Bodies() []string {
	var bodies []string
	for _, r := range m.Requests() {
		bodies = append(bodies, r.Body)
	}
	return bodies
}

// Prompts returns the last user message text of every request received so
// far.
func (m *Model) Prompts() []string {
	var prompts []string
	for _, r := range m.Requests() {
		prompts = append(prompts, r.LastUserText())
	}
	return prompts
}

// LastPrompt is the last user message text of the latest request.
func (m *Model) LastPrompt() string {
	prompts := m.Prompts()
	if len(prompts) == 0 {
		return ""
	}
	return prompts[len(prompts)-1]
}

// ServeHTTP answers one chat-completions request.
func (m *Model) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	req := Request{Body: string(body)}
	var payload struct {
		Messages []Message `json:"messages"`
	}
	_ = json.Unmarshal(body, &payload)
	req.Messages = payload.Messages

	m.mu.Lock()
	m.requests = append(m.requests, req)
	md, status, failure, release := m.mode, m.status, m.failure, m.release
	m.mu.Unlock()

	switch md {
	case modeFail:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		data, _ := json.Marshal(map[string]any{"error": map[string]any{
			"message": failure, "type": "invalid_request_error",
		}})
		_, _ = w.Write(data)
		return
	case modeBlock:
		select {
		case m.started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
			return
		case <-release:
		}
	}

	m.mu.Lock()
	script := m.script
	m.mu.Unlock()
	var resp Response
	if script != nil {
		resp = script(req)
	}
	writeStream(r.Context(), w, resp)
}

func writeStream(ctx context.Context, w http.ResponseWriter, resp Response) {
	w.Header().Set("Content-Type", "text/event-stream")
	chunk := func(delta map[string]any, finish any) {
		data, _ := json.Marshal(map[string]any{
			"id": "c", "object": "chat.completion.chunk", "created": 0, "model": "test",
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}},
		})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
	}
	if len(resp.ToolCalls) > 0 {
		calls := make([]any, len(resp.ToolCalls))
		for i, call := range resp.ToolCalls {
			args, _ := json.Marshal(call.Args)
			calls[i] = map[string]any{
				"index": i, "id": fmt.Sprintf("call_%d", i+1), "type": "function",
				"function": map[string]any{"name": call.Name, "arguments": string(args)},
			}
		}
		chunk(map[string]any{"role": "assistant", "tool_calls": calls}, nil)
		chunk(map[string]any{}, "tool_calls")
	} else {
		for i, part := range resp.Text {
			if i > 0 && resp.Delay > 0 {
				// Send what is written so far before pausing.
				_ = http.NewResponseController(w).Flush()
				select {
				case <-ctx.Done():
					return
				case <-time.After(resp.Delay):
				}
			}
			delta := map[string]any{"content": part}
			if i == 0 {
				delta["role"] = "assistant"
			}
			chunk(delta, nil)
		}
		chunk(map[string]any{}, "stop")
	}
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
}

// ContentText is a chat message content's text, whether a string or a list
// of content parts.
func ContentText(content any) string {
	switch c := content.(type) {
	case string:
		return c
	case []any:
		var b strings.Builder
		for _, part := range c {
			if p, ok := part.(map[string]any); ok {
				if s, ok := p["text"].(string); ok {
					b.WriteString(s)
				}
			}
		}
		return b.String()
	}
	return ""
}

// UserWords is the user's own words in a prompt the server wrapped in its
// envelope, as in "[...] (private, source=web) <user> hello".
func UserWords(s string) string {
	if _, after, ok := strings.Cut(s, "<user> "); ok {
		s = after
	}
	return strings.TrimSpace(s)
}
