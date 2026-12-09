package cmd

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// End-to-end tests for `aviary cert` and the server's TLS settings, run as
// separate processes like the other CLI E2E tests (see cli_env_test.go). Each
// one checks the certificate a real `aviary serve` presents in a TLS
// handshake, not just the files on disk.

// skipUntilFixed skips a test that fails until issue is fixed, unless
// AVIARY_RUN_KNOWN_BUGS is set. Remove the call once the fix merges.
func skipUntilFixed(t *testing.T, issue int) {
	t.Helper()
	if os.Getenv("AVIARY_RUN_KNOWN_BUGS") == "" {
		t.Skipf("fails until https://github.com/lsegal/aviary/issues/%d is fixed; set AVIARY_RUN_KNOWN_BUGS=1 to run", issue)
	}
}

// newTLSEnv returns a CLI env whose server serves HTTPS with tlsBlock, the
// YAML lines under server.tls (indented four spaces), or with the default
// self-signed cert when tlsBlock is empty.
func newTLSEnv(t *testing.T, tlsBlock string) *cliEnv {
	t.Helper()
	e := newCLIEnv(t)
	e.tls = true
	e.writeTLSConfig(t, tlsBlock)
	return e
}

// writeTLSConfig replaces the env's aviary.yaml with an HTTPS server config
// whose server.tls block is tlsBlock.
func (e *cliEnv) writeTLSConfig(t *testing.T, tlsBlock string) {
	t.Helper()
	cfg := fmt.Sprintf("server:\n  port: %d\n  auto_update: false\n", e.port)
	if tlsBlock != "" {
		cfg += "  tls:\n" + tlsBlock
	}
	require.NoError(t, os.WriteFile(filepath.Join(e.dataDir(), "aviary.yaml"), []byte(cfg), 0o600))
}

// selfSignedFiles returns the paths of the generated self-signed pair.
func (e *cliEnv) selfSignedFiles() (certFile, keyFile string) {
	dir := filepath.Join(e.dataDir(), "certs")
	return filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
}

// servedLeaf returns the leaf certificate the env's server presents.
func (e *cliEnv) servedLeaf(t *testing.T) *x509.Certificate {
	t.Helper()
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	conn, err := tls.DialWithDialer(dialer, "tcp", net.JoinHostPort("localhost", strconv.Itoa(e.port)), &tls.Config{
		ServerName:         "localhost",
		InsecureSkipVerify: true, //nolint:gosec // the test inspects the cert instead of verifying it
	})
	require.NoError(t, err, "TLS handshake with aviary serve")
	defer conn.Close() //nolint:errcheck
	certs := conn.ConnectionState().PeerCertificates
	require.NotEmpty(t, certs, "server presented no certificate")
	return certs[0]
}

// leafFile parses the first certificate in the PEM file at path.
func leafFile(t *testing.T, path string) *x509.Certificate {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	block, _ := pem.Decode(data)
	require.NotNil(t, block, "no PEM block in %s", path)
	leaf, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)
	return leaf
}

// requireServes requires the env's server to present the cert in certFile.
func (e *cliEnv) requireServes(t *testing.T, certFile string) *x509.Certificate {
	t.Helper()
	served := e.servedLeaf(t)
	want := leafFile(t, certFile)
	require.True(t, served.Equal(want), "served cert (serial %s) is not %s (serial %s)", served.SerialNumber, certFile, want.SerialNumber)
	return served
}

// certJSON runs `aviary cert --json` and returns its output.
func (e *cliEnv) certJSON(t *testing.T) map[string]string {
	t.Helper()
	res := e.mustRun(t, "cert", "--json")
	var got map[string]string
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &got), "%s", res)
	return got
}

// serveRefuses runs `aviary serve` and requires it to exit with an error
// instead of starting, returning its result.
func (e *cliEnv) serveRefuses(t *testing.T) cliResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := e.command(ctx, "serve")
	c.WaitDelay = 5 * time.Second
	finish := captureOutput(c)
	res, _ := finish(c.Run())
	t.Cleanup(func() { releaseDataDir(t, e.dataDir()) })
	require.NoError(t, ctx.Err(), "aviary serve started instead of refusing\n%s", res)
	require.Positive(t, res.code, "aviary serve did not fail\n%s", res)
	return res
}

// certPair writes a self-signed ECDSA cert for localhost valid from
// notBefore to notAfter, and its key, into dir.
func certPair(t *testing.T, dir, name string, notBefore, notAfter time.Time) (certFile, keyFile string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 64))
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: name},
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	certFile, keyFile = filepath.Join(dir, name+".pem"), filepath.Join(dir, name+"-key.pem")
	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))
	return certFile, keyFile
}

// validPair writes a currently valid cert pair named name into dir.
func validPair(t *testing.T, dir, name string) (certFile, keyFile string) {
	t.Helper()
	return certPair(t, dir, name, time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour))
}

// tlsPathsBlock is a server.tls block naming a custom cert and key.
func tlsPathsBlock(certFile, keyFile string) string {
	return fmt.Sprintf("    cert: %q\n    key: %q\n", certFile, keyFile)
}

func ipStrings(ips []net.IP) []string {
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		out = append(out, ip.String())
	}
	return out
}

// Scenario 1: the served self-signed cert covers exactly the configured
// names when host names are left out.
func TestCertE2E_SelfSignedSANs(t *testing.T) {
	e := newTLSEnv(t, "    sans: [aviary.test, 10.9.8.7]\n    no_host_sans: true\n")
	e.startServer(t)

	certFile, _ := e.selfSignedFiles()
	leaf := e.requireServes(t, certFile)
	assert.ElementsMatch(t, []string{"localhost", "aviary.test"}, leaf.DNSNames)
	assert.ElementsMatch(t, []string{"127.0.0.1", "::1", "10.9.8.7"}, ipStrings(leaf.IPAddresses))
}

// Scenario 2: changing sans regenerates the cert on restart, and a restart
// without a change keeps it.
func TestCertE2E_SANChangeRegeneratesOnRestart(t *testing.T) {
	e := newTLSEnv(t, "    sans: [one.test]\n    no_host_sans: true\n")
	stop := e.startServer(t)
	first := e.servedLeaf(t)
	require.Contains(t, first.DNSNames, "one.test")
	stop()

	e.writeTLSConfig(t, "    sans: [two.test]\n    no_host_sans: true\n")
	stop = e.startServer(t)
	second := e.servedLeaf(t)
	assert.NotEqual(t, first.SerialNumber, second.SerialNumber, "SAN change did not regenerate the cert")
	assert.Contains(t, second.DNSNames, "two.test")
	assert.NotContains(t, second.DNSNames, "one.test")
	stop()

	e.startServer(t)
	third := e.servedLeaf(t)
	assert.Equal(t, second.SerialNumber, third.SerialNumber, "restart without a change regenerated the cert")
}

// Scenario 3: `aviary cert --regenerate` replaces the file, but a running
// server keeps serving the old cert until it restarts.
func TestCertE2E_RegenerateWhileServing(t *testing.T) {
	e := newTLSEnv(t, "    no_host_sans: true\n")
	stop := e.startServer(t)
	certFile, _ := e.selfSignedFiles()
	before := e.requireServes(t, certFile)

	e.mustRun(t, "cert", "--regenerate")
	regenerated := leafFile(t, certFile)
	require.NotEqual(t, before.SerialNumber, regenerated.SerialNumber, "--regenerate did not replace the cert")
	assert.Equal(t, before.SerialNumber, e.servedLeaf(t).SerialNumber, "running server switched certs without a restart")

	stop()
	e.startServer(t)
	assert.Equal(t, regenerated.SerialNumber, e.servedLeaf(t).SerialNumber, "restarted server does not serve the regenerated cert")
}

// Scenario 4: a configured cert and key are served and reported.
func TestCertE2E_CustomCert(t *testing.T) {
	certFile, keyFile := validPair(t, t.TempDir(), "custom")
	e := newTLSEnv(t, tlsPathsBlock(certFile, keyFile))

	got := e.certJSON(t)
	assert.Equal(t, certFile, got["cert"])
	assert.Equal(t, keyFile, got["key"])
	assert.Equal(t, e.serverURL(), got["server_url"])

	res := e.run(t, "cert", "--regenerate")
	assert.Positive(t, res.code, "aviary cert --regenerate accepted a custom cert\n%s", res)
	assert.Contains(t, res.String(), "--regenerate only replaces the self-signed cert")

	e.startServer(t)
	e.requireServes(t, certFile)
}

// Scenario 5: the cert and key env overrides replace the YAML pair, and
// setting only one of them is rejected.
func TestCertE2E_EnvOverrides(t *testing.T) {
	t.Run("both override YAML", func(t *testing.T) {
		dir := t.TempDir()
		yamlCert, yamlKey := validPair(t, dir, "yaml")
		envCert, envKey := validPair(t, dir, "env")
		e := newTLSEnv(t, tlsPathsBlock(yamlCert, yamlKey))
		e.env = append(e.env, "AVIARY_CONFIG_SERVER_TLS_CERT="+envCert, "AVIARY_CONFIG_SERVER_TLS_KEY="+envKey)

		got := e.certJSON(t)
		assert.Equal(t, envCert, got["cert"])
		assert.Equal(t, envKey, got["key"])

		e.startServer(t)
		e.requireServes(t, envCert)
	})

	for _, only := range []string{"CERT", "KEY"} {
		t.Run("only "+only+" is rejected", func(t *testing.T) {
			certFile, keyFile := validPair(t, t.TempDir(), "partial")
			value := map[string]string{"CERT": certFile, "KEY": keyFile}[only]
			e := newTLSEnv(t, "")
			e.env = append(e.env, "AVIARY_CONFIG_SERVER_TLS_"+only+"="+value)

			res := e.run(t, "cert")
			assert.Positive(t, res.code, "aviary cert accepted only %s\n%s", only, res)
			e.serveRefuses(t)
		})
	}
}

// Scenario 6: ~ in server.tls.cert and key resolves against HOME.
func TestCertE2E_TildePaths(t *testing.T) {
	skipUntilFixed(t, 2623)
	home := t.TempDir()
	certFile, keyFile := validPair(t, filepath.Join(home, "certs"), "mk")
	e := newTLSEnv(t, "    cert: ~/certs/mk.pem\n    key: ~/certs/mk-key.pem\n")
	e.env = append(e.env, "HOME="+home, "USERPROFILE="+home)

	got := e.certJSON(t)
	assert.Equal(t, certFile, got["cert"])
	assert.Equal(t, keyFile, got["key"])

	e.startServer(t)
	e.requireServes(t, certFile)
}

// Scenario 7: SANs that are neither a host name nor an IP address are
// rejected by `aviary cert` and serve.
func TestCertE2E_InvalidSANs(t *testing.T) {
	skipUntilFixed(t, 2625)
	for _, san := range []string{"https://x", "host:443", "[::1]"} {
		t.Run(san, func(t *testing.T) {
			e := newTLSEnv(t, fmt.Sprintf("    sans: [%q]\n    no_host_sans: true\n", san))

			res := e.run(t, "cert")
			if san == "[::1]" && res.code == 0 {
				// #2625 allows accepting bracketed IPv6 by stripping the
				// brackets, as long as it is served as the IP, not a name.
				e.startServer(t)
				leaf := e.servedLeaf(t)
				assert.NotContains(t, leaf.DNSNames, san)
				assert.Contains(t, ipStrings(leaf.IPAddresses), "::1")
				return
			}
			assert.Positive(t, res.code, "aviary cert accepted SAN %q\n%s", san, res)
			assert.Contains(t, res.stdout+res.stderr, san)
			e.serveRefuses(t)
		})
	}
}

// Scenario 8: an expired custom cert is reported instead of served
// silently.
func TestCertE2E_ExpiredCustomCert(t *testing.T) {
	certFile, keyFile := certPair(t, t.TempDir(), "custom",
		time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	e := newTLSEnv(t, tlsPathsBlock(certFile, keyFile))

	// The temp paths contain the test's name, so they are removed before
	// looking for the word.
	reportsExpiry := func(out string) bool {
		for _, dir := range []string{filepath.Dir(certFile), e.configHome} {
			out = strings.ReplaceAll(out, dir, "")
		}
		return strings.Contains(strings.ToLower(out), "expired")
	}

	res := e.run(t, "cert")
	assert.True(t, reportsExpiry(res.stdout+res.stderr), "aviary cert did not report the expired cert\n%s", res)

	doctor := e.runDoctor(t, nil)
	assert.True(t, reportsExpiry(doctor.stdout+doctor.stderr), "aviary doctor did not report the expired cert\n%s", doctor)

	// Serve may refuse the cert or start with a warning; either way it
	// must say why.
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	serve := e.start(t, "serve")
	var out string
	for out == "" {
		select {
		case r := <-serve.done:
			serve.done <- r
			out = r.stdout + r.stderr
		case <-ctx.Done():
			t.Fatal("aviary serve neither started nor refused the expired cert")
		default:
			if code, err := e.mcpStatus(""); err == nil && code > 0 {
				assert.True(t, e.servedLeaf(t).Equal(leafFile(t, certFile)))
				out = serverLogs(t, e) + "\n"
			} else {
				time.Sleep(100 * time.Millisecond)
			}
		}
	}
	assert.True(t, reportsExpiry(out), "aviary serve did not report the expired cert\n%s", out)
}

// serverLogs returns the text of every log file in the env's data dir.
func serverLogs(t *testing.T, e *cliEnv) string {
	t.Helper()
	var out strings.Builder
	_ = filepath.WalkDir(e.dataDir(), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".log") {
			if data, err := os.ReadFile(path); err == nil {
				out.Write(data)
			}
		}
		return nil
	})
	return out.String()
}

// Scenario 9: with no_tls, serve answers plain HTTP and `aviary cert`
// reports an http:// server URL.
func TestCertE2E_NoTLS(t *testing.T) {
	e := newCLIEnv(t)

	got := e.certJSON(t)
	assert.Equal(t, "http://localhost:"+strconv.Itoa(e.port), got["server_url"])

	// startServer waits for a plain-HTTP MCP response.
	e.startServer(t)
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}, "tcp", net.JoinHostPort("localhost", strconv.Itoa(e.port)), &tls.Config{
		InsecureSkipVerify: true, //nolint:gosec // only checks that no TLS handshake happens
	})
	if err == nil {
		_ = conn.Close()
	}
	assert.Error(t, err, "no_tls server completed a TLS handshake")
}

// Scenario 10: a cert lock left behind more than 30s ago does not block
// `aviary cert` or serve.
func TestCertE2E_StaleLock(t *testing.T) {
	e := newTLSEnv(t, "    no_host_sans: true\n")
	certFile, _ := e.selfSignedFiles()
	lock := filepath.Join(filepath.Dir(certFile), ".lock")
	writeStaleLock := func() {
		require.NoError(t, os.MkdirAll(filepath.Dir(lock), 0o700))
		require.NoError(t, os.WriteFile(lock, nil, 0o600))
		old := time.Now().Add(-time.Minute)
		require.NoError(t, os.Chtimes(lock, old, old))
	}

	writeStaleLock()
	start := time.Now()
	e.mustRun(t, "cert")
	// The lock wait times out after 15s, so a stale lock that blocked would
	// take at least that long.
	assert.Less(t, time.Since(start), 10*time.Second, "aviary cert waited on the stale lock")
	assert.NoFileExists(t, lock)

	// Remove the cert so serve has to take the lock to generate one.
	require.NoError(t, os.Remove(certFile))
	writeStaleLock()
	e.startServer(t)
	e.requireServes(t, certFile)
}
