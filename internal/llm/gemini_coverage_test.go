package llm

import (
	"context"
	"encoding/json"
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

// TestFetchCodeAssistProject_IndividualAccountRefused reproduces issue #2803:
// loadCodeAssist answers an individual Google account with no project and an
// UNSUPPORTED_CLIENT ineligible tier, which must reach the user as an
// explanation of which accounts work rather than as a raw JSON dump.
func TestFetchCodeAssistProject_IndividualAccountRefused(t *testing.T) {
	const body = `{"allowedTiers":[{"id":"standard-tier","isDefault":true}],` +
		`"ineligibleTiers":[{"reasonCode":"UNSUPPORTED_CLIENT","reasonMessage":"This client is no longer supported for Gemini Code Assist for individuals.","tierId":"free-tier"}],` +
		`"isWorkspaceUser":false}`
	old := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
	t.Cleanup(func() { http.DefaultClient = old })

	_, err := fetchCodeAssistProject(context.Background(), "token")
	require.Error(t, err)
	assert.Contains(t, err.Error(), CodeAssistAccountNote)
	assert.Contains(t, err.Error(), "no longer supported for Gemini Code Assist for individuals")
	assert.NotContains(t, err.Error(), "allowedTiers")
}

// TestGeminiRequestConstructionErrors covers the request-building failures:
// a missing context for the fixed-URL calls and a malformed stream URL.
func TestGeminiRequestConstructionErrors(t *testing.T) {
	urls := failingDefaultClient(t)
	var noCtx context.Context // nil: http.NewRequestWithContext rejects it

	require.ErrorContains(t, pingGoogleOAuthToken(noCtx, "tok"), "nil Context")
	require.ErrorContains(t, NewGeminiProvider("k", "m").Ping(noCtx), "nil Context")

	proj, err := fetchCodeAssistProject(noCtx, "tok")
	assert.Empty(t, proj)
	require.ErrorContains(t, err, "code assist project: creating request:")

	resp, err := NewGeminiCodeAssistProvider("tok", "m").doStreamRequest(context.Background(), "://bad url", []byte("{}"))
	assert.Nil(t, resp)
	require.ErrorContains(t, err, "code assist: creating request:")

	assert.Empty(t, *urls, "no request may be sent when it cannot be built")
}

// TestGeminiCodeAssistProvider_Stream_RequestBody checks how each message
// role and media kind is mapped into the native Gemini request.
func TestGeminiCodeAssistProvider_Stream_RequestBody(t *testing.T) {
	var sent []byte
	old := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		sent, _ = io.ReadAll(r.Body)
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Body:       io.NopCloser(strings.NewReader("data: [DONE]\n")),
			Header:     http.Header{},
			Request:    r,
		}, nil
	})}
	t.Cleanup(func() { http.DefaultClient = old })

	p := NewGeminiCodeAssistProvider("tok", "gemini-x")
	p.project = "proj"
	ch, err := p.Stream(context.Background(), Request{Messages: []Message{
		{Role: RoleSystem, Content: "be brief"},
		{Role: RoleUser, Content: "  ", MediaURLs: []string{"https://example.com/not-inline.png"}},
		{Role: RoleUser, Content: "read this", MediaURLs: []string{"data:application/pdf;base64,JVBERi0="}},
		{Role: RoleAssistant, Content: "ok"},
	}})
	require.NoError(t, err)
	var types []EventType
	for ev := range ch {
		types = append(types, ev.Type)
	}
	assert.Equal(t, []EventType{EventTypeDone}, types)

	var got struct {
		Model   string `json:"model"`
		Project string `json:"project"`
		Request struct {
			Contents []struct {
				Role  string `json:"role"`
				Parts []struct {
					Text       string `json:"text"`
					InlineData *struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"contents"`
		} `json:"request"`
	}
	require.NoError(t, json.Unmarshal(sent, &got))
	assert.Equal(t, "gemini-x", got.Model)
	assert.Equal(t, "proj", got.Project)

	contents := got.Request.Contents
	require.Len(t, contents, 3, "a user message with no text and no inline media is dropped")
	assert.Equal(t, "user", contents[0].Role, "system messages are sent as user turns")
	require.Len(t, contents[0].Parts, 1)
	assert.Equal(t, "be brief", contents[0].Parts[0].Text)

	assert.Equal(t, "user", contents[1].Role)
	require.Len(t, contents[1].Parts, 2)
	assert.Equal(t, "read this", contents[1].Parts[0].Text)
	require.NotNil(t, contents[1].Parts[1].InlineData)
	assert.Equal(t, "application/pdf", contents[1].Parts[1].InlineData.MimeType)
	assert.Equal(t, "JVBERi0=", contents[1].Parts[1].InlineData.Data)

	assert.Equal(t, "model", contents[2].Role)
	assert.Equal(t, "ok", contents[2].Parts[0].Text)
}

// errAfterReader yields data and then fails, like a connection cut mid-line.
type errAfterReader struct {
	r   io.Reader
	err error
}

func (e *errAfterReader) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if err == io.EOF {
		return n, e.err
	}
	return n, err
}

func TestGeminiCodeAssistProvider_Stream_ReadError(t *testing.T) {
	old := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := &errAfterReader{
			r:   strings.NewReader("data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Hel\"}]}}]}}\n\ndata: {\"resp"),
			err: io.ErrUnexpectedEOF,
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Body:       io.NopCloser(body),
			Header:     http.Header{},
			Request:    r,
		}, nil
	})}
	t.Cleanup(func() { http.DefaultClient = old })

	p := NewGeminiCodeAssistProvider("tok", "m")
	p.project = "proj"
	ch, err := p.Stream(context.Background(), Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}})
	require.NoError(t, err)

	var events []Event
	for ev := range ch {
		events = append(events, ev)
	}
	require.Len(t, events, 2, "text, then the error; no usage or done event")
	assert.Equal(t, EventTypeText, events[0].Type)
	assert.Equal(t, "Hel", events[0].Text)
	assert.Equal(t, EventTypeError, events[1].Type)
	require.ErrorIs(t, events[1].Error, io.ErrUnexpectedEOF)
	assert.Contains(t, events[1].Error.Error(), "code assist stream:")
}
