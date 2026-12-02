package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// oauthPingServer starts a mock Anthropic API for an OAuth provider, records
// the decoded request body, and answers with respond.
func oauthPingServer(t *testing.T, respond func(w http.ResponseWriter)) *map[string]any {
	t.Helper()
	var payload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/messages", r.URL.Path)
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.NoError(t, json.Unmarshal(body, &payload))
		respond(w)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL)
	return &payload
}

func TestAnthropicOAuthProvider_Ping_SendsOneTokenMessage(t *testing.T) {
	payload := oauthPingServer(t, func(w http.ResponseWriter) { anthropicSSEResponse(w, "H") })

	err := NewAnthropicOAuthProvider("oauth-token", "claude-opus-5-5").Ping(context.Background())
	require.NoError(t, err)

	got := *payload
	assert.Equal(t, "claude-opus-5-5", got["model"])
	assert.EqualValues(t, 1, got["max_tokens"])
	messages, ok := got["messages"].([]any)
	require.True(t, ok)
	require.Len(t, messages, 1)
	msg := messages[0].(map[string]any)
	assert.Equal(t, "user", msg["role"])
	content := msg["content"].([]any)
	require.Len(t, content, 1)
	assert.Equal(t, "Hi", content[0].(map[string]any)["text"])
}

func TestAnthropicOAuthProvider_Ping_AuthError(t *testing.T) {
	oauthPingServer(t, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprint(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid bearer token"}}`)
	})

	err := NewAnthropicOAuthProvider("expired", "claude-opus-5-5").Ping(context.Background())
	require.Error(t, err)
	var apiErr *anthropic.Error
	require.True(t, errors.As(err, &apiErr), "want *anthropic.Error, got %T: %v", err, err)
	assert.Equal(t, http.StatusUnauthorized, apiErr.StatusCode)
	assert.Contains(t, err.Error(), "anthropic stream")
}

func TestAnthropicOAuthProvider_Ping_MidStreamErrorEvent(t *testing.T) {
	oauthPingServer(t, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_01\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[],\"model\":\"claude-opus-5-5\",\"usage\":{\"input_tokens\":1,\"output_tokens\":0}}}\n\n")
		_, _ = fmt.Fprint(w, "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"Overloaded\"}}\n\n")
	})

	err := NewAnthropicOAuthProvider("oauth-token", "claude-opus-5-5").Ping(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "anthropic stream")
	assert.Contains(t, err.Error(), "overloaded_error")
}

func TestAnthropicProvider_Ping_AuthErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/models", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `{"type":"error","error":{"type":"permission_error","message":"key disabled"}}`)
	}))
	defer srv.Close()

	err := newTestAnthropicProvider(srv.URL, "claude-opus-5-5").Ping(context.Background())
	var apiErr *anthropic.Error
	require.True(t, errors.As(err, &apiErr), "want *anthropic.Error, got %T: %v", err, err)
	assert.Equal(t, http.StatusForbidden, apiErr.StatusCode)
}

func TestAnthropicProvider_Stream_SystemMessageMergesIntoUserTurn(t *testing.T) {
	payload := streamAnthropicPayload(t, func(baseURL string) *AnthropicProvider {
		return newTestAnthropicProvider(baseURL, "claude-opus-5-5")
	}, Request{Messages: []Message{
		{Role: RoleUser, Content: "first"},
		{Role: RoleSystem, Content: "injected"},
		{Role: RoleAssistant, Content: "reply"},
		{Role: RoleSystem, Content: "trailing"},
	}})

	messages := payload["messages"].([]any)
	require.Len(t, messages, 3)
	var texts [][]string
	var roles []string
	for _, m := range messages {
		msg := m.(map[string]any)
		roles = append(roles, msg["role"].(string))
		var blockTexts []string
		for _, b := range msg["content"].([]any) {
			blockTexts = append(blockTexts, b.(map[string]any)["text"].(string))
		}
		texts = append(texts, blockTexts)
	}
	assert.Equal(t, []string{"user", "assistant", "user"}, roles)
	assert.Equal(t, [][]string{{"first", "injected"}, {"reply"}, {"trailing"}}, texts)
}

func TestAnthropicProvider_Stream_MessageDeltaUsageWithoutMessageStart(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"input_tokens\":12,\"output_tokens\":7,\"cache_read_input_tokens\":30,\"cache_creation_input_tokens\":4}}\n\n")
		_, _ = fmt.Fprint(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	defer srv.Close()

	ch, err := newTestAnthropicProvider(srv.URL, "claude-opus-5-5").Stream(context.Background(), Request{
		Messages: []Message{{Role: RoleUser, Content: "Hi"}},
	})
	require.NoError(t, err)
	events := collectEvents(t, ch)
	require.Len(t, events, 2)
	assert.Equal(t, EventTypeUsage, events[0].Type)
	assert.Equal(t, &Usage{InputTokens: 12, OutputTokens: 7, CacheReadTokens: 30, CacheWriteTokens: 4}, events[0].Usage)
	assert.Equal(t, EventTypeDone, events[1].Type)
}

func TestAnthropicProvider_Stream_InvalidToolArgumentsEndsWithError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		anthropicToolUseSSSEResponse(w, "{}", `{"path": `, `not json`)
	}))
	defer srv.Close()

	ch, err := newTestAnthropicProvider(srv.URL, "claude-opus-5-5").Stream(context.Background(), Request{
		Messages: []Message{{Role: RoleUser, Content: "read it"}},
	})
	require.NoError(t, err)
	events := collectEvents(t, ch)
	require.NotEmpty(t, events)
	last := events[len(events)-1]
	assert.Equal(t, EventTypeError, last.Type)
	require.Error(t, last.Error)
	assert.Contains(t, last.Error.Error(), `anthropic tool arguments for "agent_file_read"`)
	for _, ev := range events {
		assert.NotEqual(t, EventTypeToolCall, ev.Type)
		assert.NotEqual(t, EventTypeDone, ev.Type)
		assert.NotEqual(t, EventTypeUsage, ev.Type)
	}
}

func TestAnthropicMediaBlock(t *testing.T) {
	t.Run("base64 image", func(t *testing.T) {
		block, ok := anthropicMediaBlock("data:image/png;base64,iVBORw0KGgo=")
		require.True(t, ok)
		require.NotNil(t, block.OfImage)
		require.NotNil(t, block.OfImage.Source.OfBase64)
		assert.Equal(t, "iVBORw0KGgo=", block.OfImage.Source.OfBase64.Data)
	})
	t.Run("base64 pdf", func(t *testing.T) {
		block, ok := anthropicMediaBlock("data:application/pdf;base64,JVBERi0=")
		require.True(t, ok)
		require.NotNil(t, block.OfDocument)
		require.NotNil(t, block.OfDocument.Source.OfBase64)
		assert.Equal(t, "JVBERi0=", block.OfDocument.Source.OfBase64.Data)
	})
	t.Run("remote url", func(t *testing.T) {
		block, ok := anthropicMediaBlock("https://example.com/cat.jpg")
		require.True(t, ok)
		require.NotNil(t, block.OfImage)
		require.NotNil(t, block.OfImage.Source.OfURL)
		assert.Equal(t, "https://example.com/cat.jpg", block.OfImage.Source.OfURL.URL)
	})
	for name, url := range map[string]string{
		"unsupported data type": "data:text/plain;base64,aGVsbG8=",
		"pdf without base64":    "data:application/pdf,raw",
		"local file":            "file:///tmp/notes.txt",
	} {
		t.Run(name, func(t *testing.T) {
			block, ok := anthropicMediaBlock(url)
			assert.False(t, ok)
			assert.Equal(t, anthropic.ContentBlockParamUnion{}, block)
		})
	}
}

func TestAnthropicToolSchema(t *testing.T) {
	t.Run("nil schema", func(t *testing.T) {
		got := anthropicToolSchema(nil)
		assert.Equal(t, map[string]any{}, got.Properties)
		assert.Empty(t, got.Required)
		assert.Empty(t, got.ExtraFields)
	})
	t.Run("empty schema", func(t *testing.T) {
		got := anthropicToolSchema(map[string]any{})
		assert.Equal(t, map[string]any{}, got.Properties)
		assert.Empty(t, got.Required)
		assert.Empty(t, got.ExtraFields)
	})
	t.Run("nested schema keeps properties and extra keywords", func(t *testing.T) {
		got := anthropicToolSchema(map[string]any{
			"type": "object",
			"properties": map[string]any{
				"filter": map[string]any{
					"type":       "object",
					"properties": map[string]any{"tag": map[string]any{"type": "string"}},
				},
			},
			"required":             []any{"filter", "", 7, "limit"},
			"additionalProperties": false,
			"description":          "search",
		})
		assert.Equal(t, map[string]any{
			"filter": map[string]any{
				"type":       "object",
				"properties": map[string]any{"tag": map[string]any{"type": "string"}},
			},
		}, got.Properties)
		assert.Equal(t, []string{"filter", "limit"}, got.Required)
		assert.Equal(t, map[string]any{"additionalProperties": false, "description": "search"}, got.ExtraFields)
	})
	t.Run("struct schema with string required list", func(t *testing.T) {
		type schema struct {
			Type       string         `json:"type"`
			Properties map[string]any `json:"properties"`
			Required   []string       `json:"required"`
		}
		got := anthropicToolSchema(schema{
			Type:       "object",
			Properties: map[string]any{"path": map[string]any{"type": "string"}},
			Required:   []string{"path"},
		})
		assert.Equal(t, map[string]any{"path": map[string]any{"type": "string"}}, got.Properties)
		assert.Equal(t, []string{"path"}, got.Required)
		assert.Empty(t, got.ExtraFields)
	})
}
