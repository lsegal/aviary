package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
)

type agentHeaderTransport struct {
	base    http.RoundTripper
	agentID string
}

func (t agentHeaderTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	if t.agentID != "" {
		r.Header.Set("X-Aviary-Agent-ID", t.agentID)
	}
	return t.base.RoundTrip(r)
}

// callAgentProbe calls a tool through HTTPHandler that reports the session
// agent ID found in its context, sending agentID in X-Aviary-Agent-ID.
func callAgentProbe(t *testing.T, agentID string) string {
	t.Helper()

	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "probe", Version: "test"}, nil)
	sdkmcp.AddTool(srv, &sdkmcp.Tool{Name: "agent_probe"}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, _ struct{}) (*sdkmcp.CallToolResult, any, error) {
		id, ok := agent.SessionAgentIDFromContext(ctx)
		if !ok {
			id = "<none>"
		}
		return &sdkmcp.CallToolResult{Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: id}}}, nil, nil
	})

	ts := httptest.NewServer(HTTPHandler(srv))
	t.Cleanup(ts.Close)

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "probe-client", Version: "test"}, nil)
	session, err := client.Connect(context.Background(), &sdkmcp.StreamableClientTransport{
		Endpoint:             ts.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: agentHeaderTransport{base: http.DefaultTransport, agentID: agentID}},
		DisableStandaloneSSE: true,
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	res, err := session.CallTool(context.Background(), &sdkmcp.CallToolParams{Name: "agent_probe"})
	require.NoError(t, err)
	require.Len(t, res.Content, 1)
	text, ok := res.Content[0].(*sdkmcp.TextContent)
	require.True(t, ok)
	return text.Text
}

func TestHTTPHandler_AgentIDHeaderReachesToolContext(t *testing.T) {
	assert.Equal(t, "assistant", callAgentProbe(t, "assistant"))
}

func TestHTTPHandler_NoAgentIDHeaderLeavesContextUnset(t *testing.T) {
	assert.Equal(t, "<none>", callAgentProbe(t, ""))
}
