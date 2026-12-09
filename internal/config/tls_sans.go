package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
)

// NormalizeTLSSAN returns the form of a server.tls.sans entry that goes into
// the self-signed certificate: an IP address in canonical form, or a
// lowercase DNS name with an optional leading "*." wildcard. A bracketed
// IPv6 address such as "[::1]" is accepted without its brackets. It returns
// an error for anything else, such as a URL, a host:port pair, an IPv6
// address with a zone ID, or a name containing spaces. An empty or
// whitespace-only entry normalizes to "" without error.
func NormalizeTLSSAN(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil
	}
	if strings.HasPrefix(name, "[") && strings.HasSuffix(name, "]") {
		inner := name[1 : len(name)-1]
		if ip := net.ParseIP(inner); ip != nil && strings.Contains(inner, ":") {
			return ip.String(), nil
		}
		return "", errors.New("brackets are only allowed around an IPv6 address")
	}
	if ip := net.ParseIP(name); ip != nil {
		return ip.String(), nil
	}
	if strings.Contains(name, "://") {
		return "", errors.New("must be a hostname or IP address, not a URL")
	}
	if host, port, err := net.SplitHostPort(name); err == nil && host != "" && port != "" {
		return "", fmt.Errorf("must not include a port; use %q", host)
	}
	if i := strings.Index(name, "%"); i > 0 && net.ParseIP(name[:i]) != nil {
		return "", fmt.Errorf("IPv6 zone IDs cannot be in a certificate; use %q", name[:i])
	}
	lower := strings.ToLower(name)
	if err := checkDNSName(lower); err != nil {
		return "", err
	}
	return lower, nil
}

// checkDNSName reports whether name, already lowercased, is a valid DNS name
// with an optional leading "*." wildcard label.
func checkDNSName(name string) error {
	host := strings.TrimPrefix(name, "*.")
	if host == "" {
		return errors.New("wildcard needs a domain after \"*.\"")
	}
	if len(host) > 253 {
		return errors.New("DNS name is longer than 253 characters")
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" {
			return errors.New("DNS name has an empty label")
		}
		if len(label) > 63 {
			return fmt.Errorf("DNS label %q is longer than 63 characters", label)
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("DNS label %q must not start or end with a hyphen", label)
		}
		for _, r := range label {
			switch {
			case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			case r == '*':
				return errors.New("a wildcard is only allowed as the whole first label (\"*.example.com\")")
			default:
				return fmt.Errorf("invalid character %q; must be a hostname or IP address", r)
			}
		}
	}
	return nil
}

// tlsSANsEnv is the environment variable that overrides server.tls.sans.
const tlsSANsEnv = "AVIARY_CONFIG_SERVER_TLS_SANS"

// envTLSSANs returns the entries of AVIARY_CONFIG_SERVER_TLS_SANS, and
// whether it is set.
func envTLSSANs() ([]string, bool) {
	raw := strings.TrimSpace(os.Getenv(tlsSANsEnv))
	if raw == "" {
		return nil, false
	}
	var sans []string
	for _, name := range strings.Split(raw, ",") {
		if name = strings.TrimSpace(name); name != "" {
			sans = append(sans, name)
		}
	}
	return sans, true
}

// CheckTLSSANs returns an error naming the first entry of sans that
// NormalizeTLSSAN rejects, or nil when every entry is valid.
func CheckTLSSANs(sans []string) error {
	for i, name := range sans {
		if _, err := NormalizeTLSSAN(name); err != nil {
			return fmt.Errorf("server.tls.sans[%d]: invalid entry %q: %w", i, name, err)
		}
	}
	return nil
}
