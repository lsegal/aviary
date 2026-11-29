package agent

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type dedupeResult struct {
	text   string
	shared bool
	err    error
}

func callToolOnceAsync(ctx context.Context, client ToolClient, sessionID string, args map[string]any) <-chan dedupeResult {
	out := make(chan dedupeResult, 1)
	go func() {
		text, shared, err := callToolOnce(ctx, client, "a", sessionID, "issue_create", args)
		out <- dedupeResult{text, shared, err}
	}()
	return out
}

// waitForWaiters blocks until the only in-flight call has n duplicate waiters.
func waitForWaiters(t *testing.T, n int) {
	t.Helper()
	require.Eventually(t, func() bool {
		inflightToolCalls.mu.Lock()
		defer inflightToolCalls.mu.Unlock()
		for _, call := range inflightToolCalls.calls {
			return call.waiters == n
		}
		return false
	}, 5*time.Second, time.Millisecond)
}

func requireNoInflightCalls(t *testing.T) {
	t.Helper()
	inflightToolCalls.mu.Lock()
	defer inflightToolCalls.mu.Unlock()
	assert.Empty(t, inflightToolCalls.calls)
}

func TestCallToolOnce_EmptySessionIDDoesNotDedupe(t *testing.T) {
	client := &slowToolClient{started: make(chan struct{}), release: make(chan struct{})}
	args := map[string]any{"title": "Same"}

	first := callToolOnceAsync(context.Background(), client, "", args)
	<-client.started
	second := callToolOnceAsync(context.Background(), client, "", args)
	require.Eventually(t, func() bool { return client.calls.Load() == 2 }, 5*time.Second, time.Millisecond,
		"without a session the identical call runs instead of waiting")
	requireNoInflightCalls(t)
	close(client.release)

	for _, r := range []dedupeResult{<-first, <-second} {
		require.NoError(t, r.err)
		assert.Equal(t, "filed", r.text)
		assert.False(t, r.shared)
	}
}

func TestCallToolOnce_UnmarshalableArgsCallDirectly(t *testing.T) {
	client := &slowToolClient{started: make(chan struct{}), release: make(chan struct{})}
	args := map[string]any{"ch": make(chan int)}

	first := callToolOnceAsync(context.Background(), client, "s", args)
	<-client.started
	second := callToolOnceAsync(context.Background(), client, "s", args)
	require.Eventually(t, func() bool { return client.calls.Load() == 2 }, 5*time.Second, time.Millisecond,
		"args that cannot be encoded skip dedupe and run directly")
	requireNoInflightCalls(t)
	close(client.release)

	for _, r := range []dedupeResult{<-first, <-second} {
		require.NoError(t, r.err)
		assert.Equal(t, "filed", r.text)
		assert.False(t, r.shared)
	}
}

func TestCallToolOnce_DirectCallReturnsClientError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := &slowToolClient{started: make(chan struct{}), release: make(chan struct{})}

	text, shared, err := callToolOnce(ctx, client, "a", "", "issue_create", map[string]any{})
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, text)
	assert.False(t, shared)

	text, shared, err = callToolOnce(ctx, client, "a", "s", "issue_create", map[string]any{"ch": make(chan int)})
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, text)
	assert.False(t, shared)
}

func TestCallToolOnce_CancelledWaiterReturnsContextError(t *testing.T) {
	client := &slowToolClient{started: make(chan struct{}), release: make(chan struct{})}
	args := map[string]any{"title": "Cancel me"}

	first := callToolOnceAsync(context.Background(), client, "s", args)
	<-client.started

	waiterCtx, cancel := context.WithCancel(context.Background())
	second := callToolOnceAsync(waiterCtx, client, "s", args)
	waitForWaiters(t, 1)
	cancel()

	r2 := <-second
	require.ErrorIs(t, r2.err, context.Canceled)
	assert.Empty(t, r2.text)
	assert.False(t, r2.shared)

	// The first call is unaffected by the waiter giving up.
	close(client.release)
	r1 := <-first
	require.NoError(t, r1.err)
	assert.Equal(t, "filed", r1.text)
	assert.False(t, r1.shared)
	assert.EqualValues(t, 1, client.calls.Load())
	requireNoInflightCalls(t)
}

type failingSlowToolClient struct {
	slowToolClient
	err error
}

func (c *failingSlowToolClient) CallToolText(ctx context.Context, name string, args map[string]any) (string, error) {
	text, err := c.slowToolClient.CallToolText(ctx, name, args)
	if err != nil {
		return text, err
	}
	return "partial", c.err
}

func TestCallToolOnce_WaiterSharesTheFirstCallsError(t *testing.T) {
	boom := errors.New("tool failed")
	client := &failingSlowToolClient{
		slowToolClient: slowToolClient{started: make(chan struct{}), release: make(chan struct{})},
		err:            boom,
	}
	args := map[string]any{"title": "Fails"}

	first := callToolOnceAsync(context.Background(), client, "s", args)
	<-client.started
	second := callToolOnceAsync(context.Background(), client, "s", args)
	waitForWaiters(t, 1)
	close(client.release)

	r1, r2 := <-first, <-second
	require.ErrorIs(t, r1.err, boom)
	assert.False(t, r1.shared)
	require.ErrorIs(t, r2.err, boom)
	assert.True(t, r2.shared)
	assert.Equal(t, "partial", r2.text)
	assert.EqualValues(t, 1, client.calls.Load())
	requireNoInflightCalls(t)
}
