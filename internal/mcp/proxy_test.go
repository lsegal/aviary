package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

func TestResolveConfigPath(t *testing.T) {
	useTempStore(t)
	base := config.BaseDir()

	abs := filepath.Join(t.TempDir(), "cert.pem")
	assert.Equal(t, abs, resolveConfigPath(abs))
	assert.Equal(t, filepath.Join(base, "tls", "cert.pem"), resolveConfigPath(filepath.Join("tls", "cert.pem")))
	assert.Equal(t, base, resolveConfigPath(""))
}

func TestRemoteServerCertPath(t *testing.T) {
	t.Run("defaults to generated cert location", func(t *testing.T) {
		useTempStore(t)
		got, err := remoteServerCertPath()
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(store.SubDir(store.DirCerts), "cert.pem"), got)
	})

	t.Run("uses absolute configured cert", func(t *testing.T) {
		useTempStore(t)
		abs := filepath.Join(t.TempDir(), "server.pem")
		require.NoError(t, config.Save("", &config.Config{
			Server: config.ServerConfig{TLS: &config.TLSConfig{Cert: abs, Key: abs}},
		}))
		got, err := remoteServerCertPath()
		require.NoError(t, err)
		assert.Equal(t, abs, got)
	})

	t.Run("reports invalid config", func(t *testing.T) {
		useTempStore(t)
		path := config.DefaultPath()
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte("server: [unterminated\n"), 0o600))
		_, err := remoteServerCertPath()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "loading config")
	})
}

func TestLoadRemoteServerCAPoolErrors(t *testing.T) {
	t.Run("missing certificate", func(t *testing.T) {
		useTempStore(t)
		pool, err := loadRemoteServerCAPool()
		require.Error(t, err)
		assert.Nil(t, pool)
		assert.Contains(t, err.Error(), "reading certificate")
	})

	t.Run("invalid PEM", func(t *testing.T) {
		useTempStore(t)
		certPath := filepath.Join(store.SubDir(store.DirCerts), "cert.pem")
		require.NoError(t, os.WriteFile(certPath, []byte("not a certificate"), 0o600))
		pool, err := loadRemoteServerCAPool()
		require.Error(t, err)
		assert.Nil(t, pool)
		assert.Contains(t, err.Error(), "parsing certificate")
	})

	t.Run("invalid config", func(t *testing.T) {
		useTempStore(t)
		path := config.DefaultPath()
		require.NoError(t, os.WriteFile(path, []byte("server: [unterminated\n"), 0o600))
		_, err := loadRemoteServerCAPool()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "loading config")
	})
}

func TestNewRemoteHTTPTransport(t *testing.T) {
	t.Run("plain HTTP skips TLS roots", func(t *testing.T) {
		useTempStore(t)
		tr, err := newRemoteHTTPTransport("http://localhost:16677")
		require.NoError(t, err)
		require.NotNil(t, tr)
		if tr.TLSClientConfig != nil {
			assert.Nil(t, tr.TLSClientConfig.RootCAs)
		}
	})

	t.Run("HTTPS without a certificate fails", func(t *testing.T) {
		useTempStore(t)
		tr, err := newRemoteHTTPTransport("  HTTPS://localhost:16677")
		require.Error(t, err)
		assert.Nil(t, tr)
		assert.Contains(t, err.Error(), "loading TLS roots")
	})

	t.Run("HTTPS with a certificate sets roots", func(t *testing.T) {
		useTempStore(t)
		ts := httptest.NewTLSServer(http.NotFoundHandler())
		defer ts.Close()
		writeServerCertForClientTrust(t, filepath.Join(store.SubDir(store.DirCerts), "cert.pem"), ts.TLS.Certificates[0])

		tr, err := newRemoteHTTPTransport(ts.URL)
		require.NoError(t, err)
		require.NotNil(t, tr.TLSClientConfig)
		assert.NotNil(t, tr.TLSClientConfig.RootCAs)
		assert.NotSame(t, http.DefaultTransport, tr)
	})
}

func TestNewRemoteClient_MissingCertificate(t *testing.T) {
	useTempStore(t)
	ts := httptest.NewTLSServer(http.NotFoundHandler())
	defer ts.Close()

	c, err := NewRemoteClient(context.Background(), ts.URL, "tok")
	require.Error(t, err)
	assert.Nil(t, c)
	assert.Contains(t, err.Error(), "loading TLS roots")
}

func TestRemoteClient_SendsBearerTokenAndFailsAfterClose(t *testing.T) {
	old := GetDeps()
	t.Cleanup(func() { SetDeps(old) })
	SetDeps(&Deps{Agents: agent.NewManager(nil)})

	var mu sync.Mutex
	var auths []string
	handler := HTTPHandler(NewServer())
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		auths = append(auths, r.Header.Get("Authorization"))
		mu.Unlock()
		handler.ServeHTTP(w, r)
	}))
	defer ts.Close()

	c, err := NewRemoteClient(context.Background(), ts.URL, "secret-token")
	require.NoError(t, err)

	mu.Lock()
	require.NotEmpty(t, auths)
	for _, a := range auths {
		assert.Equal(t, "Bearer secret-token", a)
	}
	mu.Unlock()

	require.NoError(t, c.Close())

	tools, err := c.ListTools(context.Background())
	assert.Error(t, err)
	assert.Nil(t, tools)

	out, err := c.CallToolText(context.Background(), "ping", map[string]any{})
	assert.Error(t, err)
	assert.Empty(t, out)
}

func TestNewRemoteClient_ConnectRejected(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer ts.Close()

	c, err := NewRemoteClient(context.Background(), ts.URL, "bad-token")
	require.Error(t, err)
	assert.Nil(t, c)
	assert.Contains(t, err.Error(), "connecting to "+ts.URL+"/mcp")
}
