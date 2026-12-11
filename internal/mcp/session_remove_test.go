package mcp

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/llm"
	"github.com/lsegal/aviary/internal/store"
)

// serveUnfinishedReply is a model server that streams the start of a reply
// and then holds it open until the client hangs up, which closes hungUp.
func serveUnfinishedReply(t *testing.T) (url string, hungUp <-chan struct{}) {
	t.Helper()
	closed := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, `data: {"id":"1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","content":"Once upon a time"}}]}`+"\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
			close(closed)
		case <-release:
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	return srv.URL, closed
}

func TestSessionRemove_MidReplyStopsTheRunAndStaysRemoved(t *testing.T) {
	c := setupTitleTest(t, func(context.Context, string, string) (string, error) { return "", nil })
	modelURL, hungUp := serveUnfinishedReply(t)
	mgr := agent.NewManager(llm.NewFactory(func(string) (string, error) { return "", nil }, func(string) (llm.ProviderOptions, bool) {
		return llm.ProviderOptions{BaseURI: modelURL + "/v1"}, true
	}))
	t.Cleanup(mgr.Stop)
	mgr.Reconcile(&config.Config{Agents: []config.AgentConfig{{Name: "assistant", Model: config.Models("vllm/test")}}})
	SetDeps(&Deps{Agents: mgr})
	runner, ok := mgr.Get("assistant")
	require.True(t, ok)
	sess, err := agent.NewSessionManager().Create("assistant")
	require.NoError(t, err)

	streaming := make(chan struct{}, 1)
	runner.Prompt(agent.WithSessionID(context.Background(), sess.ID), "tell me a long story", func(e agent.StreamEvent) {
		if e.Type == agent.StreamEventText {
			select {
			case streaming <- struct{}{}:
			default:
			}
		}
	})
	select {
	case <-streaming:
	case <-time.After(10 * time.Second):
		t.Fatal("the reply did not start streaming")
	}
	require.True(t, agent.IsSessionProcessing("assistant", sess.ID))

	res, err := c.CallTool(context.Background(), "session_remove", map[string]any{"agent": "assistant", "session_id": sess.ID})
	require.NoError(t, err)
	require.False(t, res.IsError, extractText(res))
	assert.False(t, agent.IsSessionProcessing("assistant", sess.ID))
	select {
	case <-hungUp:
	case <-time.After(10 * time.Second):
		t.Fatal("removing the session did not cancel its model request")
	}
	runner.Wait()

	res, err = c.CallTool(context.Background(), "session_list", map[string]any{"agent": "assistant"})
	require.NoError(t, err)
	assert.NotContains(t, extractText(res), sess.ID)
	entries, err := os.ReadDir(filepath.Dir(store.SessionPath("assistant", sess.ID)))
	require.NoError(t, err)
	for _, e := range entries {
		assert.NotContains(t, e.Name(), sess.ID)
	}
}
