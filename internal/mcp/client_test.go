package mcp

import (
	"context"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newBareInProcessClient connects an InProcessClient to a minimal server with
// one tool, letting each test install server middleware first.
func newBareInProcessClient(t *testing.T, middleware ...sdkmcp.Middleware) *InProcessClient {
	t.Helper()
	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "client-test", Version: "test"}, nil)
	sdkmcp.AddTool(srv, &sdkmcp.Tool{Name: "echo", Description: "Echoes input"},
		func(context.Context, *sdkmcp.CallToolRequest, struct{}) (*sdkmcp.CallToolResult, any, error) {
			return &sdkmcp.CallToolResult{}, nil, nil
		})
	srv.AddReceivingMiddleware(middleware...)
	c, err := NewInProcessClient(context.Background(), srv)
	require.NoError(t, err)
	return c
}

func TestInProcessClientListToolsSkipsNilTools(t *testing.T) {
	// A server can send a JSON null in its tools array, which decodes to a
	// nil *Tool. ListTools has no nil check of its own because the SDK
	// filters these out; this guards that it never dereferences one.
	withNil := func(next sdkmcp.MethodHandler) sdkmcp.MethodHandler {
		return func(ctx context.Context, method string, req sdkmcp.Request) (sdkmcp.Result, error) {
			res, err := next(ctx, method, req)
			if list, ok := res.(*sdkmcp.ListToolsResult); ok && err == nil {
				list.Tools = append([]*sdkmcp.Tool{nil}, list.Tools...)
				list.Tools = append(list.Tools, nil)
			}
			return res, err
		}
	}
	c := newBareInProcessClient(t, withNil)
	t.Cleanup(func() { _ = c.Close() })

	tools, err := c.ListTools(context.Background())
	require.NoError(t, err)
	require.Len(t, tools, 1)
	assert.Equal(t, "echo", tools[0].Name)
	assert.Equal(t, "Echoes input", tools[0].Description)
	assert.NotNil(t, tools[0].InputSchema)
}

func TestInProcessClientListToolsErrorAfterClose(t *testing.T) {
	c := newBareInProcessClient(t)
	require.NoError(t, c.Close())

	tools, err := c.ListTools(context.Background())
	assert.Error(t, err)
	assert.Nil(t, tools)
}

func TestInProcessClientListToolsServerError(t *testing.T) {
	failList := func(next sdkmcp.MethodHandler) sdkmcp.MethodHandler {
		return func(ctx context.Context, method string, req sdkmcp.Request) (sdkmcp.Result, error) {
			if method == "tools/list" {
				return nil, assert.AnError
			}
			return next(ctx, method, req)
		}
	}
	c := newBareInProcessClient(t, failList)
	t.Cleanup(func() { _ = c.Close() })

	tools, err := c.ListTools(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), assert.AnError.Error())
	assert.Nil(t, tools)
}
