package cmd

import (
	"bytes"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/store"
	"github.com/lsegal/aviary/internal/testcert"
)

// runCertCmd runs `aviary cert` with args against a fresh data directory and
// returns its output. cfgFile must already point at the test's config.
func runCertCmd(t *testing.T, dataDir string, args ...string) (string, error) {
	t.Helper()
	store.SetDataDir(dataDir)
	t.Cleanup(func() {
		store.SetDataDir(os.Getenv("AVIARY_CONFIG_BASE_DIR"))
		certRegenerateFlag, certJSONFlag = false, false
		rootCmd.SetArgs(nil)
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	})
	certRegenerateFlag, certJSONFlag = false, false

	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetArgs(append([]string{"cert"}, args...))
	err := rootCmd.Execute()
	return out.String(), err
}

func TestCertCommandPrintsSelfSignedPaths(t *testing.T) {
	useConfigureCfgFile(t, configureTestYAML)
	dataDir := t.TempDir()

	out, err := runCertCmd(t, dataDir)
	require.NoError(t, err)

	certFile := filepath.Join(dataDir, store.DirCerts, "cert.pem")
	keyFile := filepath.Join(dataDir, store.DirCerts, "key.pem")
	assert.Equal(t, "cert: "+certFile+"\nkey:  "+keyFile+"\n", out)
	assert.FileExists(t, certFile)
	assert.FileExists(t, keyFile)
}

func TestCertCommandJSON(t *testing.T) {
	useConfigureCfgFile(t, configureTestYAML)
	dataDir := t.TempDir()

	out, err := runCertCmd(t, dataDir, "--json")
	require.NoError(t, err)

	var got map[string]string
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	assert.Equal(t, filepath.Join(dataDir, store.DirCerts, "cert.pem"), got["cert"])
	assert.Equal(t, filepath.Join(dataDir, store.DirCerts, "key.pem"), got["key"])
	assert.Equal(t, "https://localhost:17171", got["server_url"])
	assert.FileExists(t, got["cert"])
}

func TestCertCommandRegenerateReplacesCert(t *testing.T) {
	useConfigureCfgFile(t, configureTestYAML)
	dataDir := t.TempDir()
	certFile := filepath.Join(dataDir, store.DirCerts, "cert.pem")

	_, err := runCertCmd(t, dataDir)
	require.NoError(t, err)
	before, err := os.ReadFile(certFile)
	require.NoError(t, err)

	_, err = runCertCmd(t, dataDir)
	require.NoError(t, err)
	unchanged, err := os.ReadFile(certFile)
	require.NoError(t, err)
	assert.Equal(t, before, unchanged, "cert changed without --regenerate")

	_, err = runCertCmd(t, dataDir, "--regenerate")
	require.NoError(t, err)
	after, err := os.ReadFile(certFile)
	require.NoError(t, err)
	assert.NotEqual(t, before, after)
}

func TestCertCommandConfigLoadError(t *testing.T) {
	useConfigureCfgFile(t, configureInvalidYAML)
	dataDir := t.TempDir()

	_, err := runCertCmd(t, dataDir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "loading config")
	assert.NoDirExists(t, filepath.Join(dataDir, store.DirCerts))
}

func TestCertCommandMissingConfiguredTLSFiles(t *testing.T) {
	dir := t.TempDir()
	certFile := filepath.Join(dir, "missing-cert.pem")
	keyFile := filepath.Join(dir, "missing-key.pem")
	cfg := map[string]any{"server": map[string]any{"tls": map[string]string{"cert": certFile, "key": keyFile}}}
	// JSON is valid YAML and quotes Windows paths safely.
	contents, err := json.Marshal(cfg)
	require.NoError(t, err)
	useConfigureCfgFile(t, string(contents))
	dataDir := t.TempDir()

	out, err := runCertCmd(t, dataDir, "--json")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid TLS configuration")
	assert.Contains(t, err.Error(), "server.tls.cert: cannot read certificate file")
	assert.NotContains(t, out, `"cert"`)
	assert.NoDirExists(t, filepath.Join(dataDir, store.DirCerts))
}

func TestCertCommandRejectsInvalidSANs(t *testing.T) {
	t.Setenv("AVIARY_CONFIG_SERVER_TLS_SANS", "")
	for _, san := range []string{"https://aviary.lan", "192.168.1.20:443", "fe80::1%en0", "bad name"} {
		t.Run(san, func(t *testing.T) {
			useConfigureCfgFile(t, "server:\n  port: 17171\n  tls:\n    sans: ["+strconv.Quote(san)+"]\n")
			dataDir := t.TempDir()

			_, err := runCertCmd(t, dataDir)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "invalid entry "+strconv.Quote(san))
			assert.NoFileExists(t, filepath.Join(dataDir, store.DirCerts, "cert.pem"))
		})
	}
}

func TestCertCommandRejectsInvalidEnvSANs(t *testing.T) {
	t.Setenv("AVIARY_CONFIG_SERVER_TLS_SANS", "nas.lan,bad name")
	useConfigureCfgFile(t, configureTestYAML)

	_, err := runCertCmd(t, t.TempDir())
	require.Error(t, err)
	assert.Contains(t, err.Error(), `invalid entry "bad name"`)
}

func TestCertCommandAcceptsBracketedIPv6SAN(t *testing.T) {
	t.Setenv("AVIARY_CONFIG_SERVER_TLS_SANS", "")
	useConfigureCfgFile(t, "server:\n  port: 17171\n  tls:\n    sans: [\"[fe80::1]\"]\n")
	dataDir := t.TempDir()

	_, err := runCertCmd(t, dataDir)
	require.NoError(t, err)
	pemBytes, err := os.ReadFile(filepath.Join(dataDir, store.DirCerts, "cert.pem"))
	require.NoError(t, err)
	block, _ := pem.Decode(pemBytes)
	require.NotNil(t, block)
	leaf, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)
	assert.True(t, slices.ContainsFunc(leaf.IPAddresses, net.ParseIP("fe80::1").Equal), "cert IPs: %v", leaf.IPAddresses)
	assert.NotContains(t, leaf.DNSNames, "[fe80::1]")
}

func TestCertCommandWarnsExpiredConfiguredCert(t *testing.T) {
	certFile, keyFile := testcert.WriteExpired(t)
	cfg := map[string]any{"server": map[string]any{"tls": map[string]string{"cert": certFile, "key": keyFile}}}
	contents, err := json.Marshal(cfg)
	require.NoError(t, err)
	useConfigureCfgFile(t, string(contents))

	out, err := runCertCmd(t, t.TempDir())
	require.NoError(t, err, "an expired cert is still printed so it can be found and renewed")
	assert.Contains(t, out, "[WARN] server.tls.cert:")
	assert.Contains(t, out, "expired on 2020-01-01 00:00:00 UTC")
	assert.Contains(t, out, "cert: "+certFile+"\n")
}

func TestCertCommandWarnsInvalidNoHostSANs(t *testing.T) {
	useConfigureCfgFile(t, configureTestYAML)
	t.Setenv("AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS", "yes")

	out, err := runCertCmd(t, t.TempDir())
	require.NoError(t, err)
	assert.Contains(t, out, `[WARN] AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS: value "yes" is not a boolean`)
}

func TestCertCommandNoWarningsForValidSettings(t *testing.T) {
	useConfigureCfgFile(t, configureTestYAML)
	t.Setenv("AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS", "true")

	out, err := runCertCmd(t, t.TempDir())
	require.NoError(t, err)
	assert.NotContains(t, out, "[WARN]")
}

// useTLSCfg writes a config whose server.tls block is tlsCfg.
func useTLSCfg(t *testing.T, tlsCfg map[string]string) {
	t.Helper()
	// JSON is valid YAML and quotes Windows paths safely.
	contents, err := json.Marshal(map[string]any{"server": map[string]any{"tls": tlsCfg}})
	require.NoError(t, err)
	useConfigureCfgFile(t, string(contents))
}

func TestCertCommandRejectsPartialTLSConfig(t *testing.T) {
	certFile, keyFile := testcert.WriteExpired(t)
	for _, tc := range []struct {
		name    string
		yaml    map[string]string
		env     map[string]string
		wantMsg string
	}{
		{name: "env cert only", env: map[string]string{"AVIARY_CONFIG_SERVER_TLS_CERT": certFile}, wantMsg: "set by AVIARY_CONFIG_SERVER_TLS_CERT"},
		{name: "env key only", env: map[string]string{"AVIARY_CONFIG_SERVER_TLS_KEY": keyFile}, wantMsg: "set by AVIARY_CONFIG_SERVER_TLS_KEY"},
		{name: "yaml cert only", yaml: map[string]string{"cert": certFile}, wantMsg: "cert set: true, key set: false"},
		{name: "yaml key only", yaml: map[string]string{"key": keyFile}, wantMsg: "cert set: false, key set: true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("AVIARY_CONFIG_SERVER_TLS_CERT", "")
			t.Setenv("AVIARY_CONFIG_SERVER_TLS_KEY", "")
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			if tc.yaml != nil {
				useTLSCfg(t, tc.yaml)
			} else {
				useConfigureCfgFile(t, configureTestYAML)
			}
			dataDir := t.TempDir()

			out, err := runCertCmd(t, dataDir)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "invalid TLS configuration")
			assert.Contains(t, err.Error(), "server.tls: tls.cert and tls.key must both be set")
			assert.Contains(t, err.Error(), tc.wantMsg)
			assert.NotRegexp(t, `(?m)^cert: `, out)
			assert.NoDirExists(t, filepath.Join(dataDir, store.DirCerts), "fell back to a self-signed cert")
		})
	}
}

func TestCertCommandRegenerateWithCustomCertFails(t *testing.T) {
	certFile, keyFile := testcert.WriteExpired(t)
	useTLSCfg(t, map[string]string{"cert": certFile, "key": keyFile})
	before, err := os.ReadFile(certFile)
	require.NoError(t, err)
	dataDir := t.TempDir()

	out, err := runCertCmd(t, dataDir, "--regenerate")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--regenerate only replaces the self-signed cert")
	assert.Contains(t, err.Error(), certFile)
	assert.NotRegexp(t, `(?m)^cert: `, out)
	after, err := os.ReadFile(certFile)
	require.NoError(t, err)
	assert.Equal(t, before, after)
	assert.NoDirExists(t, filepath.Join(dataDir, store.DirCerts))
}

func TestCertCommandExpandsHomeInConfiguredPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AVIARY_CONFIG_SERVER_TLS_CERT", "")
	t.Setenv("AVIARY_CONFIG_SERVER_TLS_KEY", "")
	certFile, keyFile := testcert.WriteExpired(t)
	require.NoError(t, os.Rename(certFile, filepath.Join(home, "mk.pem")))
	require.NoError(t, os.Rename(keyFile, filepath.Join(home, "mk-key.pem")))
	useConfigureCfgFile(t, "server:\n  tls:\n    cert: ~/mk.pem\n    key: ~/mk-key.pem\n")
	dataDir := t.TempDir()

	out, err := runCertCmd(t, dataDir)
	require.NoError(t, err)
	assert.Contains(t, out, "cert: "+filepath.Join(home, "mk.pem")+"\n")
	assert.Contains(t, out, "key:  "+filepath.Join(home, "mk-key.pem")+"\n")
	assert.NoDirExists(t, filepath.Join(dataDir, store.DirCerts))
}

func TestCertCommandRejectsUnparseableConfiguredCert(t *testing.T) {
	t.Setenv("AVIARY_CONFIG_SERVER_TLS_CERT", "")
	t.Setenv("AVIARY_CONFIG_SERVER_TLS_KEY", "")
	dir := t.TempDir()
	certFile := filepath.Join(dir, "cert.pem")
	keyFile := filepath.Join(dir, "key.pem")
	// The files exist, so the config checks pass, but neither holds PEM data.
	require.NoError(t, os.WriteFile(certFile, []byte("not a certificate"), 0o600))
	require.NoError(t, os.WriteFile(keyFile, []byte("not a key"), 0o600))
	useTLSCfg(t, map[string]string{"cert": certFile, "key": keyFile})
	dataDir := t.TempDir()

	out, err := runCertCmd(t, dataDir, "--json")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "loading TLS cert:")
	assert.NotContains(t, err.Error(), "invalid TLS configuration")
	assert.NotContains(t, out, `"cert"`)
	assert.NoDirExists(t, filepath.Join(dataDir, store.DirCerts), "fell back to a self-signed cert")
}
