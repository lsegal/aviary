package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

// testCert builds an in-memory cert valid until notAfter for dnsNames and ips.
func testCert(t *testing.T, notAfter time.Time, dnsNames []string, ips []net.IP) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test"},
		NotBefore:    notAfter.Add(-48 * time.Hour),
		NotAfter:     notAfter,
		DNSNames:     dnsNames,
		IPAddresses:  ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func TestCertCovers(t *testing.T) {
	future := time.Now().Add(time.Hour)
	ok := testCert(t, future, []string{"localhost", "nas.lan"}, []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")})

	assert.True(t, certCovers(ok, []string{"localhost", "127.0.0.1", "::1"}))
	assert.True(t, certCovers(ok, nil))
	assert.False(t, certCovers(tls.Certificate{}, nil), "empty chain")
	assert.False(t, certCovers(tls.Certificate{Certificate: [][]byte{[]byte("not der")}}, nil), "unparseable leaf")
	expired := testCert(t, time.Now().Add(-time.Hour), []string{"localhost"}, nil)
	assert.False(t, certCovers(expired, []string{"localhost"}), "expired leaf")
	assert.False(t, certCovers(ok, []string{"missing.example"}), "missing DNS name")
	assert.False(t, certCovers(ok, []string{"192.0.2.1"}), "missing IP address")
}

func TestTLSFiles_MismatchedConfiguredPair(t *testing.T) {
	setupServerDataDir(t)
	dir := t.TempDir()
	certA, keyA := filepath.Join(dir, "a.pem"), filepath.Join(dir, "a.key")
	certB, keyB := filepath.Join(dir, "b.pem"), filepath.Join(dir, "b.key")
	_, err := generateSelfSigned(certA, keyA, config.TLSConfig{NoHostSANs: true})
	require.NoError(t, err)
	_, err = generateSelfSigned(certB, keyB, config.TLSConfig{NoHostSANs: true})
	require.NoError(t, err)

	certFile, keyFile, err := TLSFiles(config.TLSConfig{Cert: certA, Key: keyB}, false)
	assert.Error(t, err, "cert and key from different pairs")
	assert.Empty(t, certFile)
	assert.Empty(t, keyFile)

	garbage := filepath.Join(dir, "garbage.pem")
	require.NoError(t, os.WriteFile(garbage, []byte("not a pem"), 0o600))
	_, _, err = TLSFiles(config.TLSConfig{Cert: garbage, Key: keyA}, false)
	assert.Error(t, err, "unparseable cert")
}

func TestTLSFiles_SelfSignedLockFailure(t *testing.T) {
	setupServerDataDir(t)
	certDir := store.SubDir(store.DirCerts)
	require.NoError(t, os.RemoveAll(certDir))
	// A regular file where the cert dir belongs makes the lock's MkdirAll fail.
	require.NoError(t, os.WriteFile(certDir, nil, 0o600))

	certFile, keyFile, err := TLSFiles(config.TLSConfig{}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "creating cert dir")
	wantCert, wantKey := certPaths()
	assert.Equal(t, wantCert, certFile)
	assert.Equal(t, wantKey, keyFile)

	_, err = LoadOrGenerateTLS(config.TLSConfig{})
	assert.ErrorContains(t, err, "creating cert dir")
}

func TestLockCerts_DirUnderRegularFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	unlock, err := lockCerts(filepath.Join(file, "certs"))
	assert.Nil(t, unlock)
	assert.ErrorContains(t, err, "creating cert dir")
}

func TestLockCerts_OpenError(t *testing.T) {
	boom := errors.New("boom")
	orig := openCertLock
	openCertLock = func(string) (*os.File, error) { return nil, boom }
	t.Cleanup(func() { openCertLock = orig })

	unlock, err := lockCerts(t.TempDir())
	assert.Nil(t, unlock)
	assert.ErrorIs(t, err, boom)
	assert.ErrorContains(t, err, "locking cert dir")
}

func TestLockCerts_TimesOutWhileHeld(t *testing.T) {
	origTimeout, origPoll := certLockTimeout, certLockPoll
	certLockTimeout, certLockPoll = 50*time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() { certLockTimeout, certLockPoll = origTimeout, origPoll })

	dir := t.TempDir()
	unlock, err := lockCerts(dir)
	require.NoError(t, err)
	defer unlock()

	start := time.Now()
	second, err := lockCerts(dir)
	assert.Nil(t, second)
	assert.ErrorContains(t, err, "timed out waiting for cert lock")
	assert.GreaterOrEqual(t, time.Since(start), certLockTimeout)
	// The held lock is left in place for its owner.
	_, statErr := os.Stat(filepath.Join(dir, ".lock"))
	assert.NoError(t, statErr)
}

func TestLockCerts_WaitsForRelease(t *testing.T) {
	origPoll := certLockPoll
	certLockPoll = 5 * time.Millisecond
	t.Cleanup(func() { certLockPoll = origPoll })

	dir := t.TempDir()
	unlock, err := lockCerts(dir)
	require.NoError(t, err)
	go func() {
		time.Sleep(30 * time.Millisecond)
		unlock()
	}()

	second, err := lockCerts(dir)
	require.NoError(t, err)
	second()
	_, statErr := os.Stat(filepath.Join(dir, ".lock"))
	assert.True(t, os.IsNotExist(statErr))
}

func TestGenerateSelfSigned_WriteFailures(t *testing.T) {
	cfg := config.TLSConfig{NoHostSANs: true}

	t.Run("cert dir under regular file", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(file, nil, 0o600))
		_, err := generateSelfSigned(filepath.Join(file, "cert.pem"), filepath.Join(file, "key.pem"), cfg)
		assert.ErrorContains(t, err, "creating cert dir")
	})

	t.Run("cert path is a directory", func(t *testing.T) {
		dir := t.TempDir()
		certFile := filepath.Join(dir, "cert.pem")
		require.NoError(t, os.Mkdir(certFile, 0o700))
		_, err := generateSelfSigned(certFile, filepath.Join(dir, "key.pem"), cfg)
		assert.ErrorContains(t, err, "writing cert")
		_, statErr := os.Stat(filepath.Join(dir, "key.pem"))
		assert.True(t, os.IsNotExist(statErr), "no key is written without a cert")
	})

	t.Run("key path is a directory", func(t *testing.T) {
		dir := t.TempDir()
		keyFile := filepath.Join(dir, "key.pem")
		require.NoError(t, os.Mkdir(keyFile, 0o700))
		_, err := generateSelfSigned(filepath.Join(dir, "cert.pem"), keyFile, cfg)
		assert.ErrorContains(t, err, "writing key")
	})
}

func TestServerListen_WarnsExpiredCustomCert(t *testing.T) {
	setupServerDataDir(t)
	for _, k := range []string{"AVIARY_CONFIG_SERVER_TLS_CERT", "AVIARY_CONFIG_SERVER_TLS_KEY", "AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS", "AVIARY_CONFIG_SERVER_NO_TLS"} {
		t.Setenv(k, "")
	}
	cert := testCert(t, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), []string{"localhost"}, nil)
	keyDER, err := x509.MarshalECPrivateKey(cert.PrivateKey.(*ecdsa.PrivateKey))
	require.NoError(t, err)
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "exp.pem"), filepath.Join(dir, "exp-key.pem")
	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}), 0o600))
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))

	logs := captureSlog(t)
	srv := &Server{cfg: &config.Config{Server: config.ServerConfig{Port: freeTCPPort(t), TLS: &config.TLSConfig{Cert: certFile, Key: keyFile}}}}
	ln, err := srv.listen()
	require.NoError(t, err)
	_ = ln.Close()
	out := logs.String()
	assert.Contains(t, out, "level=WARN")
	assert.Contains(t, out, "field=server.tls.cert")
	assert.Contains(t, out, "expired on 2020-01-01 00:00:00 UTC")
}
