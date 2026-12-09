package config

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// CertExpiryWarnWindow is how far ahead of a configured certificate's
// NotAfter date ServerTLSIssues starts warning that it expires soon.
const CertExpiryWarnWindow = 30 * 24 * time.Hour

// tlsNow is the clock ServerTLSIssues checks certificate validity against;
// tests replace it.
var tlsNow = time.Now

// ServerTLSIssues reports problems with the server's effective TLS settings
// that loading the key pair does not catch: a configured certificate that has
// expired, is not yet valid, or expires within CertExpiryWarnWindow, and an
// AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS value that is not a boolean and so is
// ignored. Config validation, `aviary cert`, and serve startup all use it.
func ServerTLSIssues(s ServerConfig) []Issue {
	var issues []Issue
	if raw := strings.TrimSpace(os.Getenv("AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS")); raw != "" {
		if _, err := strconv.ParseBool(raw); err != nil {
			issues = append(issues, Issue{LevelWarning, "AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS",
				fmt.Sprintf("value %q is not a boolean (use true or false); it is ignored", raw)})
		}
	}
	if s.TLS != nil {
		for i, name := range s.TLS.SANs {
			if _, err := NormalizeTLSSAN(name); err != nil {
				issues = append(issues, Issue{LevelError, fmt.Sprintf("server.tls.sans[%d]", i),
					fmt.Sprintf("invalid entry %q: %v", name, err)})
			}
		}
	}
	if sans, ok := envTLSSANs(); ok {
		for _, name := range sans {
			if _, err := NormalizeTLSSAN(name); err != nil {
				issues = append(issues, Issue{LevelError, tlsSANsEnv, fmt.Sprintf("invalid entry %q: %v", name, err)})
			}
		}
	}
	if EffectiveServerNoTLS(s) {
		return issues
	}
	t := EffectiveServerTLS(s)
	if t.Cert == "" || t.Key == "" {
		return issues
	}
	leaf, err := readLeafCert(t.Cert)
	if err != nil {
		// A missing or unreadable file is reported elsewhere.
		return issues
	}
	now := tlsNow()
	const layout = "2006-01-02 15:04:05 MST"
	switch {
	case now.After(leaf.NotAfter):
		issues = append(issues, Issue{LevelWarning, "server.tls.cert",
			fmt.Sprintf("certificate %q expired on %s; clients will reject it until it is renewed", t.Cert, leaf.NotAfter.UTC().Format(layout))})
	case now.Before(leaf.NotBefore):
		issues = append(issues, Issue{LevelWarning, "server.tls.cert",
			fmt.Sprintf("certificate %q is not valid until %s; clients will reject it until then", t.Cert, leaf.NotBefore.UTC().Format(layout))})
	case leaf.NotAfter.Sub(now) < CertExpiryWarnWindow:
		issues = append(issues, Issue{LevelWarning, "server.tls.cert",
			fmt.Sprintf("certificate %q expires on %s; renew it soon", t.Cert, leaf.NotAfter.UTC().Format(layout))})
	}
	return issues
}

// readLeafCert parses the first CERTIFICATE block in a PEM file, which
// tls.LoadX509KeyPair treats as the leaf.
func readLeafCert(path string) (*x509.Certificate, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			return nil, fmt.Errorf("no certificate found in %s", path)
		}
		if block.Type == "CERTIFICATE" {
			return x509.ParseCertificate(block.Bytes)
		}
	}
}
