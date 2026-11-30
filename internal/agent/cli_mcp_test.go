package agent

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newEchoMCPServer returns an MCP server with a single tool named name that
// echoes its "text" argument back.
func newEchoMCPServer(name string) *sdkmcp.Server {
	server := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "job", Version: "1"}, nil)
	server.AddTool(&sdkmcp.Tool{Name: name, InputSchema: map[string]any{"type": "object"}},
		func(_ context.Context, req *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
			var args struct {
				Text string `json:"text"`
			}
			_ = json.Unmarshal(req.Params.Arguments, &args)
			return &sdkmcp.CallToolResult{Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: name + ":" + args.Text}}}, nil
		})
	return server
}

func toolNames(t *testing.T, sess *sdkmcp.ClientSession) []string {
	t.Helper()
	res, err := sess.ListTools(context.Background(), nil)
	require.NoError(t, err)
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func TestServeScopedMCP_ServesOnlyItsServerUntilReleased(t *testing.T) {
	ctx := context.Background()
	url, token, release, err := ServeScopedMCP(newEchoMCPServer("job_tool"))
	require.NoError(t, err)
	require.NotNil(t, release)
	assert.True(t, strings.HasPrefix(token, "aviary_job_"), token)
	assert.Len(t, token, len("aviary_job_")+64, "32 random bytes, hex encoded")

	wantURL, err := cliMCPURL()
	require.NoError(t, err)
	assert.Equal(t, wantURL, url, "job scopes share the CLI sessions' endpoint")

	// A second job gets its own token and its own tools.
	_, otherToken, otherRelease, err := ServeScopedMCP(newEchoMCPServer("other_tool"))
	require.NoError(t, err)
	t.Cleanup(otherRelease)
	assert.NotEqual(t, token, otherToken)

	sess, err := connectCLIMCP(ctx, url, token)
	require.NoError(t, err)
	assert.Equal(t, []string{"job_tool"}, toolNames(t, sess))
	res, err := sess.CallTool(ctx, &sdkmcp.CallToolParams{Name: "job_tool", Arguments: map[string]any{"text": "hi"}})
	require.NoError(t, err)
	require.False(t, res.IsError)
	assert.Equal(t, "job_tool:hi", res.Content[0].(*sdkmcp.TextContent).Text)
	_, err = sess.CallTool(ctx, &sdkmcp.CallToolParams{Name: "other_tool"})
	assert.Error(t, err, "another job's tool is not reachable with this token")
	_ = sess.Close()

	otherSess, err := connectCLIMCP(ctx, url, otherToken)
	require.NoError(t, err)
	assert.Equal(t, []string{"other_tool"}, toolNames(t, otherSess))
	_ = otherSess.Close()

	_, err = connectCLIMCP(ctx, url, "aviary_job_"+strings.Repeat("0", 64))
	assert.Error(t, err, "an unknown token is rejected")

	release()
	cliMCP.mu.Lock()
	_, stillRegistered := cliMCP.scopes[token]
	_, otherRegistered := cliMCP.scopes[otherToken]
	cliMCP.mu.Unlock()
	assert.False(t, stillRegistered, "release removes the scope")
	assert.True(t, otherRegistered, "release leaves other scopes alone")
	_, err = connectCLIMCP(ctx, url, token)
	assert.Error(t, err, "a released token no longer works")
}

func TestServeScopedMCP_ListenerError(t *testing.T) {
	_, err := cliMCPURL() // run the once so the stored result below sticks
	require.NoError(t, err)
	cliMCP.mu.Lock()
	savedURL, savedErr := cliMCP.url, cliMCP.err
	cliMCP.url, cliMCP.err = "", errors.New("starting CLI MCP listener: boom")
	cliMCP.mu.Unlock()
	t.Cleanup(func() {
		cliMCP.mu.Lock()
		cliMCP.url, cliMCP.err = savedURL, savedErr
		cliMCP.mu.Unlock()
	})
	before := len(cliMCP.scopes)

	url, token, release, err := ServeScopedMCP(newEchoMCPServer("job_tool"))
	assert.EqualError(t, err, "starting CLI MCP listener: boom")
	assert.Empty(t, url)
	assert.Empty(t, token)
	assert.Nil(t, release)
	assert.Len(t, cliMCP.scopes, before, "no scope is registered")
}

func TestCLIScopes_TokenGenerationError(t *testing.T) {
	boom := errors.New("no entropy")
	orig := cliScopeRandRead
	cliScopeRandRead = func([]byte) (int, error) { return 0, boom }
	t.Cleanup(func() { cliScopeRandRead = orig })
	before := len(cliMCP.scopes)

	scope, err := newCLIToolScope([]ToolInfo{{Name: "memory_search"}})
	assert.ErrorIs(t, err, boom)
	assert.Nil(t, scope)

	url, token, release, err := ServeScopedMCP(newEchoMCPServer("job_tool"))
	assert.ErrorIs(t, err, boom)
	assert.Empty(t, url)
	assert.Empty(t, token)
	assert.Nil(t, release)
	assert.Len(t, cliMCP.scopes, before, "no scope is registered")
}

func TestCLIMCPURL_ReturnsTheSameEndpoint(t *testing.T) {
	first, err := cliMCPURL()
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(first, "http://127.0.0.1:"), first)
	assert.True(t, strings.HasSuffix(first, "/mcp"), first)
	second, err := cliMCPURL()
	require.NoError(t, err)
	assert.Equal(t, first, second, "the listener starts once")
}

func TestStartCLIMCP_ListenError(t *testing.T) {
	boom := errors.New("address in use")
	url, err := startCLIMCP(func(string, string) (net.Listener, error) { return nil, boom })
	assert.ErrorIs(t, err, boom)
	assert.ErrorContains(t, err, "starting CLI MCP listener")
	assert.Empty(t, url)
}

// failingListener accepts no connections: Accept fails at once.
type failingListener struct{ err error }

func (l failingListener) Accept() (net.Conn, error) { return nil, l.err }
func (failingListener) Close() error                { return nil }
func (failingListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 4321}
}

// signalHandler reports each log record's message on a channel.
type signalHandler struct{ msgs chan string }

func (h signalHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h signalHandler) Handle(_ context.Context, r slog.Record) error {
	select {
	case h.msgs <- r.Message:
	default:
	}
	return nil
}
func (h signalHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h signalHandler) WithGroup(string) slog.Handler      { return h }

func TestStartCLIMCP_LogsWhenServingStops(t *testing.T) {
	msgs := make(chan string, 8)
	prev := slog.Default()
	slog.SetDefault(slog.New(signalHandler{msgs: msgs}))
	t.Cleanup(func() { slog.SetDefault(prev) })

	var network, address string
	url, err := startCLIMCP(func(n, a string) (net.Listener, error) {
		network, address = n, a
		return failingListener{err: errors.New("accept failed")}, nil
	})
	require.NoError(t, err)
	assert.Equal(t, "tcp", network)
	assert.Equal(t, "127.0.0.1:0", address, "the endpoint only listens on loopback")
	assert.Equal(t, "http://127.0.0.1:4321/mcp", url)

	select {
	case msg := <-msgs:
		assert.Equal(t, "agent: CLI MCP listener stopped", msg)
	case <-time.After(10 * time.Second):
		t.Fatal("no warning logged when the listener stopped")
	}
}

func TestServeCLIMCP_RequiresAKnownBearerToken(t *testing.T) {
	scope, err := newCLIToolScope([]ToolInfo{{Name: "memory_search"}})
	require.NoError(t, err)
	t.Cleanup(scope.release)

	for _, header := range []string{"", "Basic " + scope.token, "Bearer ", "Bearer nope", scope.token} {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("{}"))
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		rec := httptest.NewRecorder()
		serveCLIMCP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "header %q", header)
		assert.Equal(t, "Unauthorized\n", rec.Body.String(), "header %q", header)
	}

	// The scope's own token reaches its MCP handler, which answers a
	// non-MCP request itself rather than with Unauthorized.
	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	req.Header.Set("Authorization", "Bearer "+scope.token)
	rec := httptest.NewRecorder()
	serveCLIMCP(rec, req)
	assert.NotEqual(t, http.StatusUnauthorized, rec.Code)
}

func TestNewCLIToolScope_DefaultsMissingSchemas(t *testing.T) {
	scope, err := newCLIToolScope([]ToolInfo{
		{Name: "memory_search", Description: "Search memory"},
		{Name: "task_run", Description: "Run a task", InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"name": map[string]any{"type": "string"}},
		}},
	})
	require.NoError(t, err)
	t.Cleanup(scope.release)
	assert.True(t, strings.HasPrefix(scope.token, "aviary_cli_"), scope.token)

	url, err := cliMCPURL()
	require.NoError(t, err)
	sess, err := connectCLIMCP(context.Background(), url, scope.token)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })
	res, err := sess.ListTools(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, res.Tools, 2)
	byName := map[string]*sdkmcp.Tool{}
	for _, tool := range res.Tools {
		byName[tool.Name] = tool
	}
	assert.Equal(t, "Search memory", byName["memory_search"].Description)
	assert.Equal(t, map[string]any{"type": "object"}, byName["memory_search"].InputSchema)
	assert.Contains(t, byName["task_run"].InputSchema, "properties")
}

func TestCLIToolScope_CallRejectsInvalidArguments(t *testing.T) {
	scope := &cliToolScope{}
	client := &recordingToolClient{}
	scope.setTurn(&cliTurnState{ctx: context.Background(), runner: &AgentRunner{}, emit: func(StreamEvent) { /* events are not asserted in this test */ }, client: client})

	res, err := scope.call("memory_search", &sdkmcp.CallToolRequest{Params: &sdkmcp.CallToolParamsRaw{
		Name:      "memory_search",
		Arguments: json.RawMessage(`{"query":`),
	}})
	assert.ErrorContains(t, err, "invalid arguments for memory_search")
	assert.Nil(t, res)
	assert.Empty(t, client.calls, "the tool is not called")
}

func TestCLIToolScope_CallReportsACanceledTurn(t *testing.T) {
	hold := &TurnHold{}
	hold.Engage()
	ctx, cancel := context.WithCancel(WithTurnHold(context.Background(), hold))
	cancel()
	var events []StreamEvent
	client := &recordingToolClient{}
	scope := &cliToolScope{}
	scope.setTurn(&cliTurnState{ctx: ctx, runner: &AgentRunner{}, emit: func(e StreamEvent) { events = append(events, e) }, client: client})

	// A nil request carries no arguments, which is not an error.
	res, err := scope.call("memory_search", nil)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, res)
	require.Len(t, events, 1)
	assert.Equal(t, StreamEventStop, events[0].Type)
	assert.Empty(t, client.calls, "a canceled turn starts no tool call")
}
