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

// ServerTLSIssues reports problems with the server's effective TLS settings,
// AVIARY_CONFIG_SERVER_TLS_* overrides included. Errors: only one of the cert
// and key is set, or a configured file cannot be read. Warnings: a configured
// certificate that has expired, is not yet valid, or expires within
// CertExpiryWarnWindow, and an AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS value
// that is not a boolean and so is ignored. Config validation, `aviary cert`,
// and serve startup all use it.
func ServerTLSIssues(s ServerConfig) []Issue {
	issues := serverTLSFileIssues(s)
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
	if HasErrors(issues) {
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

// serverTLSFileIssues reports a cert set without its key, or a key without
// its cert, and configured cert or key files that cannot be read. Either one
// would otherwise make the server fall back to the self-signed cert or fail
// to start. It checks the effective settings, so a half-set env override is
// caught too.
func serverTLSFileIssues(s ServerConfig) []Issue {
	t := EffectiveServerTLS(s)
	certSet, keySet := t.Cert != "", t.Key != ""
	var issues []Issue
	if certSet != keySet {
		issues = append(issues, Issue{LevelError, "server.tls",
			fmt.Sprintf("tls.cert and tls.key must both be set or both be empty (cert set: %v, key set: %v)%s",
				certSet, keySet, tlsEnvSource())})
	}
	if certSet {
		if _, err := os.Stat(t.Cert); err != nil {
			issues = append(issues, Issue{LevelError, "server.tls.cert", fmt.Sprintf("cannot read certificate file %q: %v", t.Cert, err)})
		}
	}
	if keySet {
		if _, err := os.Stat(t.Key); err != nil {
			issues = append(issues, Issue{LevelError, "server.tls.key", fmt.Sprintf("cannot read key file %q: %v", t.Key, err)})
		}
	}
	return issues
}

// tlsEnvSource names the AVIARY_CONFIG_SERVER_TLS_CERT and _KEY overrides
// that are set, so an error about the pair points at the env var when the
// YAML is not the cause.
func tlsEnvSource() string {
	var set []string
	for _, name := range []string{"AVIARY_CONFIG_SERVER_TLS_CERT", "AVIARY_CONFIG_SERVER_TLS_KEY"} {
		if strings.TrimSpace(os.Getenv(name)) != "" {
			set = append(set, name)
		}
	}
	if len(set) == 0 {
		return ""
	}
	return "; set by " + strings.Join(set, " and ")
}

// HasErrors reports whether any issue is an error.
func HasErrors(issues []Issue) bool {
	for _, issue := range issues {
		if issue.Level == LevelError {
			return true
		}
	}
	return false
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
