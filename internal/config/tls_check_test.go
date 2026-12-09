package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeTestCert writes a self-signed cert valid from notBefore to notAfter
// and its key into a temp dir and returns their paths.
func writeTestCert(t *testing.T, notBefore, notAfter time.Time) (certFile, keyFile string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		DNSNames:     []string{"localhost"},
		NotBefore:    notBefore,
		NotAfter:     notAfter,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	dir := t.TempDir()
	certFile, keyFile = filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))
	return certFile, keyFile
}

func clearTLSEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"AVIARY_CONFIG_SERVER_TLS_CERT", "AVIARY_CONFIG_SERVER_TLS_KEY", "AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS", "AVIARY_CONFIG_SERVER_NO_TLS"} {
		t.Setenv(k, "")
	}
}

func TestServerTLSIssues_CertValidity(t *testing.T) {
	clearTLSEnv(t)
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	old := tlsNow
	tlsNow = func() time.Time { return now }
	t.Cleanup(func() { tlsNow = old })

	cases := []struct {
		name      string
		from, to  time.Time
		wantParts []string
	}{
		{"expired", time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), []string{"expired on 2020-01-01 00:00:00 UTC", "renewed"}},
		{"expires soon", now.AddDate(-1, 0, 0), now.Add(10 * 24 * time.Hour), []string{"expires on 2026-06-11", "renew it soon"}},
		{"not yet valid", now.Add(24 * time.Hour), now.AddDate(1, 0, 0), []string{"not valid until 2026-06-02"}},
		{"valid", now.AddDate(-1, 0, 0), now.Add(CertExpiryWarnWindow + time.Hour), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cert, key := writeTestCert(t, tc.from, tc.to)
			s := ServerConfig{TLS: &TLSConfig{Cert: cert, Key: key}}
			msgs := issueMessages(ServerTLSIssues(s), "server.tls.cert")
			if tc.wantParts == nil {
				assert.Empty(t, msgs)
				return
			}
			require.Len(t, msgs, 1)
			for _, part := range tc.wantParts {
				assert.Contains(t, msgs[0], part)
			}
			// Validate, and so the doctor and serve startup, report it too.
			assert.Equal(t, msgs, issueMessages(Validate(&Config{Server: s}, nil), "server.tls.cert"))
		})
	}
}

func TestServerTLSIssues_ExpiredCertSources(t *testing.T) {
	clearTLSEnv(t)
	cert, key := writeTestCert(t, time.Now().AddDate(-2, 0, 0), time.Now().AddDate(-1, 0, 0))

	t.Run("env override", func(t *testing.T) {
		t.Setenv("AVIARY_CONFIG_SERVER_TLS_CERT", cert)
		t.Setenv("AVIARY_CONFIG_SERVER_TLS_KEY", key)
		msgs := issueMessages(ServerTLSIssues(ServerConfig{}), "server.tls.cert")
		require.Len(t, msgs, 1)
		assert.Contains(t, msgs[0], "expired on")
	})

	t.Run("no_tls skips the cert", func(t *testing.T) {
		s := ServerConfig{NoTLS: true, TLS: &TLSConfig{Cert: cert, Key: key}}
		assert.Empty(t, ServerTLSIssues(s))
	})

	t.Run("unparseable cert is left to other checks", func(t *testing.T) {
		bad := filepath.Join(t.TempDir(), "bad.pem")
		require.NoError(t, os.WriteFile(bad, []byte("not a cert"), 0o600))
		assert.Empty(t, ServerTLSIssues(ServerConfig{TLS: &TLSConfig{Cert: bad, Key: key}}))
	})

	t.Run("missing cert is an error without an expiry warning", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing.pem")
		issues := ServerTLSIssues(ServerConfig{TLS: &TLSConfig{Cert: missing, Key: key}})
		require.Len(t, issues, 1)
		assert.Equal(t, LevelError, issues[0].Level)
		assert.Contains(t, issues[0].Message, "cannot read certificate file")
	})
}

func TestServerTLSIssues_PartialPair(t *testing.T) {
	cert, key := writeTestCert(t, time.Now().AddDate(-1, 0, 0), time.Now().AddDate(1, 0, 0))

	for _, tc := range []struct {
		name, certEnv, keyEnv string
		yaml                  *TLSConfig
		wantSource            string
	}{
		{name: "env cert only", certEnv: cert, wantSource: "set by AVIARY_CONFIG_SERVER_TLS_CERT"},
		{name: "env key only", keyEnv: key, wantSource: "set by AVIARY_CONFIG_SERVER_TLS_KEY"},
		{name: "yaml cert only", yaml: &TLSConfig{Cert: cert}},
		{name: "yaml key only", yaml: &TLSConfig{Key: key}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearTLSEnv(t)
			if tc.certEnv != "" {
				t.Setenv("AVIARY_CONFIG_SERVER_TLS_CERT", tc.certEnv)
			}
			if tc.keyEnv != "" {
				t.Setenv("AVIARY_CONFIG_SERVER_TLS_KEY", tc.keyEnv)
			}
			s := ServerConfig{TLS: tc.yaml}
			issues := ServerTLSIssues(s)
			assert.True(t, HasErrors(issues))
			msgs := issueMessages(issues, "server.tls")
			require.Len(t, msgs, 1)
			assert.Contains(t, msgs[0], "tls.cert and tls.key must both be set")
			if tc.wantSource != "" {
				assert.Contains(t, msgs[0], tc.wantSource)
			} else {
				assert.NotContains(t, msgs[0], "set by")
			}
			assert.True(t, hasIssue(Validate(&Config{Server: s}, nil), "tls.cert and tls.key must both be set"))
		})
	}

	t.Run("env completes the yaml pair", func(t *testing.T) {
		clearTLSEnv(t)
		t.Setenv("AVIARY_CONFIG_SERVER_TLS_KEY", key)
		assert.False(t, HasErrors(ServerTLSIssues(ServerConfig{TLS: &TLSConfig{Cert: cert}})))
	})
}

func TestServerTLSIssues_NoHostSANsEnv(t *testing.T) {
	clearTLSEnv(t)

	t.Run("non-boolean value is reported", func(t *testing.T) {
		t.Setenv("AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS", "yes")
		issues := ServerTLSIssues(ServerConfig{})
		require.Len(t, issues, 1)
		assert.Equal(t, LevelWarning, issues[0].Level)
		assert.Equal(t, "AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS", issues[0].Field)
		assert.Contains(t, issues[0].Message, `"yes"`)
		assert.Contains(t, issueMessages(Validate(&Config{}, nil), "AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS"), issues[0].Message)
		assert.False(t, EffectiveServerTLS(ServerConfig{}).NoHostSANs)
	})

	t.Run("reported even with no_tls", func(t *testing.T) {
		t.Setenv("AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS", "nope")
		assert.Len(t, ServerTLSIssues(ServerConfig{NoTLS: true}), 1)
	})

	t.Run("boolean value is accepted", func(t *testing.T) {
		t.Setenv("AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS", "true")
		assert.Empty(t, ServerTLSIssues(ServerConfig{}))
	})
}
