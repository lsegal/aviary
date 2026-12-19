package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lsegal/aviary/internal/buildinfo"
)

// ToolInfo is a minimal MCP tool descriptor used for dynamic discovery.
type ToolInfo struct {
	Name        string
	Description string
	InputSchema any
}

// Client is the interface for calling Aviary MCP tools.
type Client interface {
	// ListTools returns all discoverable MCP tools from the connected server.
	ListTools(ctx context.Context) ([]ToolInfo, error)
	// CallTool invokes an MCP tool by name with the given arguments.
	CallTool(ctx context.Context, name string, args any) (*sdkmcp.CallToolResult, error)
	// CallToolText invokes an MCP tool and concatenates text content in the result.
	CallToolText(ctx context.Context, name string, args any) (string, error)
	// Close releases any resources held by the client.
	Close() error
}

// InProcessClient calls an MCP server directly via an in-memory transport,
// bypassing the network entirely.
type InProcessClient struct {
	server  *sdkmcp.Server
	session *sdkmcp.ClientSession
	cancel  context.CancelFunc
}

// NewInProcessClient creates a client connected directly to srv.
// The caller must call Close() when done.
func NewInProcessClient(ctx context.Context, srv *sdkmcp.Server) (*InProcessClient, error) {
	clientTransport, serverTransport := sdkmcp.NewInMemoryTransports()

	connCtx, cancel := context.WithCancel(ctx)

	// Start the server side of the in-memory connection. Its error is
	// ignored: the connection closing is normal on shutdown, and a failed
	// server connect surfaces as the client connect error below.
	go func() { _, _ = srv.Connect(connCtx, serverTransport, nil) }()

	// Connect the client side.
	c := sdkmcp.NewClient(&sdkmcp.Implementation{
		Name:    "aviary-cli",
		Version: buildinfo.Version,
	}, cliClientOptions())

	session, err := c.Connect(connCtx, clientTransport, nil)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("connecting in-process client: %w", err)
	}

	return &InProcessClient{
		server:  srv,
		session: session,
		cancel:  cancel,
	}, nil
}

// CallTool invokes the named tool on the in-process server.
func (c *InProcessClient) CallTool(ctx context.Context, name string, args any) (*sdkmcp.CallToolResult, error) {
	logToolCall("inprocess", name, args)
	return c.session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name:      name,
		Arguments: args,
	})
}

// CallToolWithProgress invokes the named tool, handing its progress messages
// to onProgress, which reports whether a message is the call's last.
func (c *InProcessClient) CallToolWithProgress(ctx context.Context, name string, args any, onProgress func(string) bool) (*sdkmcp.CallToolResult, error) {
	logToolCall("inprocess", name, args)
	return callToolWithProgress(ctx, c.session, name, args, onProgress)
}

// ListTools returns discoverable tools from the in-process server.
func (c *InProcessClient) ListTools(ctx context.Context) ([]ToolInfo, error) {
	res, err := c.session.ListTools(ctx, &sdkmcp.ListToolsParams{})
	if err != nil {
		return nil, err
	}
	// The SDK's ClientSession.ListTools already drops nil and invalid tools.
	out := make([]ToolInfo, 0, len(res.Tools))
	for _, t := range res.Tools {
		out = append(out, ToolInfo{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema})
	}
	return out, nil
}

// CallToolText invokes a tool and returns concatenated text content.
func (c *InProcessClient) CallToolText(ctx context.Context, name string, args any) (string, error) {
	result, err := c.CallTool(ctx, name, args)
	if err != nil {
		return "", err
	}
	return extractText(result), nil
}

// Close shuts down the in-process connection.
func (c *InProcessClient) Close() error {
	c.cancel()
	return c.session.Close()
}

// extractText returns concatenated text content from a CallToolResult.
func extractText(result *sdkmcp.CallToolResult) string {
	if result == nil {
		return ""
	}
	var out []byte
	for _, c := range result.Content {
		data, _ := json.Marshal(c)
		var m map[string]any
		if err := json.Unmarshal(data, &m); err == nil {
			if t, ok := m["text"].(string); ok {
				out = append(out, []byte(t)...)
			}
		}
	}
	return string(out)
}
