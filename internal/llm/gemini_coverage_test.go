package llm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingDefaultClient replaces http.DefaultClient with one whose transport
// always fails, and records the URLs it was asked to fetch.
func failingDefaultClient(t *testing.T) *[]string {
	t.Helper()
	var urls []string
	old := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		urls = append(urls, r.URL.String())
		return nil, errors.New("dial refused")
	})}
	t.Cleanup(func() { http.DefaultClient = old })
	return &urls
}

func TestGeminiTransportErrorsAreWrapped(t *testing.T) {
	tests := []struct {
		name    string
		call    func(context.Context) error
		prefix  string
		urlPart string
	}{
		{
			name:    "oauth token ping",
			call:    func(ctx context.Context) error { return NewGeminiCodeAssistProvider("tok", "m").Ping(ctx) },
			prefix:  "gemini oauth ping:",
			urlPart: "access_token=tok",
		},
		{
			name: "code assist project lookup",
			call: func(ctx context.Context) error {
				proj, err := fetchCodeAssistProject(ctx, "tok")
				assert.Empty(t, proj)
				return err
			},
			prefix:  "code assist project:",
			urlPart: ":loadCodeAssist",
		},
		{
			name:    "api key ping",
			call:    func(ctx context.Context) error { return NewGeminiProvider("k3y", "m").Ping(ctx) },
			prefix:  "gemini ping:",
			urlPart: "key=k3y",
		},
		{
			name: "code assist stream",
			call: func(ctx context.Context) error {
				p := NewGeminiCodeAssistProvider("tok", "m")
				p.project = "cached-project" // skip the project lookup
				ch, err := p.Stream(ctx, Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}})
				assert.Nil(t, ch)
				return err
			},
			prefix:  "code assist stream:",
			urlPart: ":streamGenerateContent",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			urls := failingDefaultClient(t)
			err := tc.call(context.Background())
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.prefix)
			assert.Contains(t, err.Error(), "dial refused")
			require.Len(t, *urls, 1, "transport errors must not be retried")
			assert.Contains(t, (*urls)[0], tc.urlPart)
		})
	}
}

func TestGeminiCodeAssistProvider_Stream_CancelDuringRetryWait(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var streamCalls atomic.Int32
	old := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		streamCalls.Add(1)
		// Cancel after the 503 is in hand, so the provider observes the
		// cancellation while waiting to retry rather than inside Do.
		cancel()
		return &http.Response{
			StatusCode: http.StatusServiceUnavailable,
			Status:     "503 Service Unavailable",
			Body:       io.NopCloser(strings.NewReader("busy")),
			Request:    r,
		}, nil
	})}
	t.Cleanup(func() { http.DefaultClient = old })

	p := NewGeminiCodeAssistProvider("tok", "m")
	p.project = "cached-project"

	start := time.Now()
	ch, err := p.Stream(ctx, Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}})
	assert.Nil(t, ch)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, int32(1), streamCalls.Load(), "no retry after cancellation")
	assert.Less(t, time.Since(start), 2*time.Second, "cancellation must cut the retry delay short")
}
