package testcert

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	notAfter := time.Now().Add(time.Hour).Truncate(time.Second)
	cert := New(t, Options{
		NotBefore: notAfter.Add(-2 * time.Hour),
		NotAfter:  notAfter,
		DNSNames:  []string{"localhost"},
		IPs:       []net.IP{net.ParseIP("127.0.0.1")},
	})
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	require.NoError(t, err)
	assert.Equal(t, "localhost", leaf.Subject.CommonName, "default common name")
	assert.Equal(t, []string{"localhost"}, leaf.DNSNames)
	assert.True(t, leaf.IPAddresses[0].Equal(net.ParseIP("127.0.0.1")))
	assert.True(t, leaf.NotAfter.Equal(notAfter))
	assert.Equal(t, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, leaf.ExtKeyUsage)
	require.NoError(t, leaf.VerifyHostname("localhost"))

	named := New(t, Options{CommonName: "test", NotBefore: leaf.NotBefore, NotAfter: notAfter})
	namedLeaf, err := x509.ParseCertificate(named.Certificate[0])
	require.NoError(t, err)
	assert.Equal(t, "test", namedLeaf.Subject.CommonName)
	assert.NotEqual(t, leaf.SerialNumber, namedLeaf.SerialNumber, "serials are random")
}

func TestWriteExpired(t *testing.T) {
	certFile, keyFile := WriteExpired(t)
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	require.NoError(t, err, "the files are a matching PEM cert and key")
	assert.Equal(t, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), pair.Leaf.NotAfter.UTC())
	assert.Equal(t, time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC), pair.Leaf.NotBefore.UTC())
}
