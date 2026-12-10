// Package testcert builds self-signed ECDSA certificates for tests, either in
// memory or as PEM cert and key files.
package testcert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Options describes a test certificate.
type Options struct {
	// CommonName is the subject common name; empty means "localhost".
	CommonName string
	// NotBefore and NotAfter bound the validity window.
	NotBefore, NotAfter time.Time
	// DNSNames and IPs are the subject alternative names.
	DNSNames []string
	IPs      []net.IP
}

// New returns a self-signed server-auth certificate described by o.
func New(t testing.TB, o Options) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 64))
	require.NoError(t, err)
	cn := o.CommonName
	if cn == "" {
		cn = "localhost"
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: cn},
		DNSNames:              o.DNSNames,
		IPAddresses:           o.IPs,
		NotBefore:             o.NotBefore,
		NotAfter:              o.NotAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// Write creates the certificate described by o and writes it and its key as
// PEM files named <name>.pem and <name>-key.pem into dir, creating dir when
// needed. It returns the two paths.
func Write(t testing.TB, dir, name string, o Options) (certFile, keyFile string) {
	t.Helper()
	cert := New(t, o)
	keyDER, err := x509.MarshalECPrivateKey(cert.PrivateKey.(*ecdsa.PrivateKey))
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	certFile, keyFile = filepath.Join(dir, name+".pem"), filepath.Join(dir, name+"-key.pem")
	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}), 0o600))
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))
	return certFile, keyFile
}

// WriteExpired writes a localhost cert and key that expired on 2020-01-01 UTC,
// like an old mkcert cert, into a temp dir and returns their paths.
func WriteExpired(t testing.TB) (certFile, keyFile string) {
	t.Helper()
	return Write(t, t.TempDir(), "exp", Options{
		DNSNames:  []string{"localhost"},
		NotBefore: time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:  time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
	})
}
