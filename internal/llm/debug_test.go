package llm

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func gzipBytes(t *testing.T, s string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, err := zw.Write([]byte(s))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func TestNewOAuthClient_DebugDisabled(t *testing.T) {
	t.Setenv("AVIARY_DEBUG_HTTP", "0")
	c := newOAuthClient()
	cli, ok := c.Transport.(*cliEmulatingTransport)
	require.True(t, ok, "transport should be cliEmulatingTransport")
	assert.Equal(t, http.DefaultTransport, cli.base)
}

func TestNewOAuthClient_DebugEnabled(t *testing.T) {
	t.Setenv("AVIARY_DEBUG_HTTP", "1")
	c := newOAuthClient()
	cli, ok := c.Transport.(*cliEmulatingTransport)
	require.True(t, ok, "transport should be cliEmulatingTransport")
	dbg, ok := cli.base.(*debugTransport)
	require.True(t, ok, "inner transport should be debugTransport")
	assert.Equal(t, http.DefaultTransport, dbg.base)
}

func TestNewOAuthClient_SendsCLIHeaders(t *testing.T) {
	t.Setenv("AVIARY_DEBUG_HTTP", "1")
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	req.Header.Set("X-Stainless-Lang", "go")
	resp, err := newOAuthClient().Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	assert.Equal(t, "ok", string(body))
	assert.Equal(t, "js", got.Get("X-Stainless-Lang"))
	assert.Equal(t, "node", got.Get("X-Stainless-Runtime"))
	assert.Equal(t, "MacOS", got.Get("X-Stainless-Os"))
	assert.Equal(t, "0.128.0", got.Get("X-Stainless-Package-Version"))
	assert.Equal(t, "v26.12.1", got.Get("X-Stainless-Runtime-Version"))
	assert.Equal(t, "arm64", got.Get("X-Stainless-Arch"))
	assert.Equal(t, "600", got.Get("X-Stainless-Timeout"))
	assert.Equal(t, "gzip, deflate, br, zstd", got.Get("Accept-Encoding"))
	// The caller's request must not be mutated.
	assert.Equal(t, "go", req.Header.Get("X-Stainless-Lang"))
}

func TestCLIEmulatingTransport_DecompressesGzip(t *testing.T) {
	payload := gzipBytes(t, `{"hello":"world"}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Encoding", "GZIP")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	c := &http.Client{Transport: &cliEmulatingTransport{base: http.DefaultTransport}}
	resp, err := c.Get(srv.URL)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, `{"hello":"world"}`, string(body))
	assert.Empty(t, resp.Header.Get("Content-Encoding"))
	assert.Equal(t, int64(-1), resp.ContentLength)
}

func TestCLIEmulatingTransport_PassesThroughUncompressed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Encoding", "identity")
		_, _ = w.Write([]byte("plain"))
	}))
	defer srv.Close()

	c := &http.Client{Transport: &cliEmulatingTransport{base: http.DefaultTransport}}
	resp, err := c.Get(srv.URL)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "plain", string(body))
	assert.Equal(t, "identity", resp.Header.Get("Content-Encoding"))
}

func TestCLIEmulatingTransport_InvalidGzip(t *testing.T) {
	base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Encoding": []string{"gzip"}},
			Body:       io.NopCloser(strings.NewReader("not gzip")),
			Request:    r,
		}, nil
	})
	req := httptest.NewRequest(http.MethodGet, "http://example.invalid/", nil)
	resp, err := (&cliEmulatingTransport{base: base}).RoundTrip(req)
	require.Error(t, err)
	require.NotNil(t, resp, "original response is returned alongside the gzip error")
	assert.Equal(t, "gzip", resp.Header.Get("Content-Encoding"))
}

func TestCLIEmulatingTransport_BaseError(t *testing.T) {
	wantErr := errors.New("dial failed")
	base := roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, wantErr })
	req := httptest.NewRequest(http.MethodGet, "http://example.invalid/", nil)
	resp, err := (&cliEmulatingTransport{base: base}).RoundTrip(req)
	assert.ErrorIs(t, err, wantErr)
	assert.Nil(t, resp)
}

func TestCLIEmulatingTransport_NilResponse(t *testing.T) {
	base := roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, nil })
	req := httptest.NewRequest(http.MethodGet, "http://example.invalid/", nil)
	resp, err := (&cliEmulatingTransport{base: base}).RoundTrip(req)
	assert.NoError(t, err)
	assert.Nil(t, resp)
}

func TestDebugTransport_PreservesBodies(t *testing.T) {
	var seen string
	base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		seen = string(b)
		return &http.Response{
			StatusCode: http.StatusCreated,
			Status:     "201 Created",
			Header:     http.Header{"X-Api-Key": []string{"secret"}},
			Body:       io.NopCloser(strings.NewReader("response")),
			Request:    r,
		}, nil
	})
	req := httptest.NewRequest(http.MethodPost, "http://example.invalid/", strings.NewReader("request"))
	resp, err := (&debugTransport{base: base}).RoundTrip(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, "request", seen)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "response", string(body))
	assert.Equal(t, http.StatusCreated, resp.StatusCode)
}
