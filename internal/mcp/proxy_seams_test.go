package mcp

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/store"
)

func TestNewRemoteHTTPTransport_TLSConfigBase(t *testing.T) {
	ts := httptest.NewTLSServer(http.NotFoundHandler())
	defer ts.Close()

	t.Run("creates TLS config when base has none", func(t *testing.T) {
		useTempStore(t)
		writeServerCertForClientTrust(t, filepath.Join(store.SubDir(store.DirCerts), "cert.pem"), ts.TLS.Certificates[0])
		old := baseRemoteHTTPTransport
		t.Cleanup(func() { baseRemoteHTTPTransport = old })
		baseRemoteHTTPTransport = func() *http.Transport { return &http.Transport{} }

		tr, err := newRemoteHTTPTransport(ts.URL)
		require.NoError(t, err)
		require.NotNil(t, tr.TLSClientConfig)
		assert.NotNil(t, tr.TLSClientConfig.RootCAs)
	})

	t.Run("clones existing TLS config", func(t *testing.T) {
		useTempStore(t)
		writeServerCertForClientTrust(t, filepath.Join(store.SubDir(store.DirCerts), "cert.pem"), ts.TLS.Certificates[0])
		baseTLS := &tls.Config{ServerName: "aviary.test"}
		old := baseRemoteHTTPTransport
		t.Cleanup(func() { baseRemoteHTTPTransport = old })
		baseRemoteHTTPTransport = func() *http.Transport { return &http.Transport{TLSClientConfig: baseTLS} }

		tr, err := newRemoteHTTPTransport(ts.URL)
		require.NoError(t, err)
		require.NotNil(t, tr.TLSClientConfig)
		assert.NotSame(t, baseTLS, tr.TLSClientConfig)
		assert.Equal(t, "aviary.test", tr.TLSClientConfig.ServerName)
		assert.NotNil(t, tr.TLSClientConfig.RootCAs)
		assert.Nil(t, baseTLS.RootCAs, "base TLS config must not be mutated")
	})
}

func TestLoadRemoteServerCAPool_SystemPoolFallback(t *testing.T) {
	ts := httptest.NewTLSServer(http.NotFoundHandler())
	defer ts.Close()
	leaf, err := x509.ParseCertificate(ts.TLS.Certificates[0].Certificate[0])
	require.NoError(t, err)

	for name, lookup := range map[string]func() (*x509.CertPool, error){
		"system pool error": func() (*x509.CertPool, error) { return nil, errors.New("no system roots") },
		"nil system pool":   func() (*x509.CertPool, error) { return nil, nil },
	} {
		t.Run(name, func(t *testing.T) {
			useTempStore(t)
			writeServerCertForClientTrust(t, filepath.Join(store.SubDir(store.DirCerts), "cert.pem"), ts.TLS.Certificates[0])
			old := systemCertPool
			t.Cleanup(func() { systemCertPool = old })
			systemCertPool = lookup

			pool, err := loadRemoteServerCAPool()
			require.NoError(t, err)
			require.NotNil(t, pool)
			_, err = leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "127.0.0.1"})
			assert.NoError(t, err, "fallback pool must trust the server certificate")
		})
	}
}

// fakeNilToolServer is a minimal Streamable HTTP MCP server whose tools/list
// response contains a null entry, which the SDK server never emits.
func fakeNilToolServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(req.ID) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{
				"protocolVersion": "2025-06-18",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "fake", "version": "1"},
			}
		case "tools/list":
			result = map[string]any{"tools": []any{
				nil,
				map[string]any{"name": "echo", "description": "Echo input", "inputSchema": map[string]any{"type": "object"}},
			}}
		default:
			result = map[string]any{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
}

func TestRemoteClient_ListToolsSkipsNilTools(t *testing.T) {
	ts := fakeNilToolServer(t)
	defer ts.Close()

	c, err := NewRemoteClient(context.Background(), ts.URL, "tok")
	require.NoError(t, err)
	defer func() { _ = c.Close() }()

	tools, err := c.ListTools(context.Background())
	require.NoError(t, err)
	require.Len(t, tools, 1)
	assert.Equal(t, "echo", tools[0].Name)
	assert.Equal(t, "Echo input", tools[0].Description)
	assert.NotNil(t, tools[0].InputSchema)
}
