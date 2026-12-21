package mcp

import (
	"context"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// registerProgressHandler stores a handler for token that records every
// message it receives, removing it when the test ends.
func registerProgressHandler(t *testing.T, token string) *[]string {
	t.Helper()
	var got []string
	progressHandlers.Store(token, func(message string) { got = append(got, message) })
	t.Cleanup(func() { progressHandlers.Delete(token) })
	return &got
}

func TestCLIClientOptionsProgressHandlerIgnoresMissingParams(t *testing.T) {
	handler := cliClientOptions().ProgressNotificationHandler
	require.NotNil(t, handler)
	got := registerProgressHandler(t, "progress-test-nil")

	assert.NotPanics(t, func() { handler(context.Background(), nil) })
	assert.NotPanics(t, func() {
		handler(context.Background(), &sdkmcp.ProgressNotificationClientRequest{})
	})
	assert.Empty(t, *got)
}

func TestCLIClientOptionsProgressHandlerRoutesByToken(t *testing.T) {
	handler := cliClientOptions().ProgressNotificationHandler
	got := registerProgressHandler(t, "progress-test-route")
	other := registerProgressHandler(t, "progress-test-other")

	handler(context.Background(), &sdkmcp.ProgressNotificationClientRequest{
		Params: &sdkmcp.ProgressNotificationParams{ProgressToken: "progress-test-route", Message: "halfway"},
	})
	handler(context.Background(), &sdkmcp.ProgressNotificationClientRequest{
		Params: &sdkmcp.ProgressNotificationParams{ProgressToken: "progress-test-unknown", Message: "lost"},
	})

	assert.Equal(t, []string{"halfway"}, *got)
	assert.Empty(t, *other)
}
