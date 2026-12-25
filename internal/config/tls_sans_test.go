package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeTLSSAN(t *testing.T) {
	valid := map[string]string{
		"aviary.lan":      "aviary.lan",
		"Aviary.LAN":      "aviary.lan",
		"*.lan":           "*.lan",
		"nas":             "nas",
		"my_host.lan":     "my_host.lan",
		"192.168.1.20":    "192.168.1.20",
		"::1":             "::1",
		"[::1]":           "::1",
		"[fe80::1]":       "fe80::1",
		"::ffff:10.0.0.1": "10.0.0.1",
		"  nas.lan  ":     "nas.lan",
		"":                "",
	}
	for in, want := range valid {
		got, err := NormalizeTLSSAN(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}

	invalid := map[string]string{
		"https://aviary.lan":             "not a URL",
		"192.168.1.20:443":               `use "192.168.1.20"`,
		"aviary.lan:8443":                `use "aviary.lan"`,
		"[::1]:443":                      `use "::1"`,
		"fe80::1%en0":                    `use "fe80::1"`,
		"bad name":                       "invalid character ' '",
		"[aviary.lan]":                   "brackets",
		"[10.0.0.1]":                     "brackets",
		"a..b":                           "empty label",
		"aviary.lan.":                    "empty label",
		"-nas.lan":                       "hyphen",
		"foo.*.lan":                      "wildcard",
		"*.":                             "wildcard",
		"nas/lan":                        "invalid character",
		strings.Repeat("a.", 127) + "a":  "longer than 253 characters",
		strings.Repeat("a", 64) + ".lan": "longer than 63 characters",
	}
	for in, want := range invalid {
		_, err := NormalizeTLSSAN(in)
		require.Error(t, err, in)
		assert.Contains(t, err.Error(), want, in)
	}
}

func TestValidate_ServerTLSSANs(t *testing.T) {
	t.Setenv(tlsSANsEnv, "")
	cfg := &Config{Server: ServerConfig{TLS: &TLSConfig{SANs: []string{"aviary.lan", "https://aviary.lan", "[::1]", "192.168.1.20:443"}}}}
	issues := Validate(cfg, nil)
	assert.Empty(t, issueMessages(issues, "server.tls.sans[0]"))
	require.Len(t, issueMessages(issues, "server.tls.sans[1]"), 1)
	assert.Contains(t, issueMessages(issues, "server.tls.sans[1]")[0], `invalid entry "https://aviary.lan"`)
	assert.Empty(t, issueMessages(issues, "server.tls.sans[2]"))
	require.Len(t, issueMessages(issues, "server.tls.sans[3]"), 1)
	for _, iss := range issues {
		if iss.Field == "server.tls.sans[1]" {
			assert.Equal(t, LevelError, iss.Level)
		}
	}
}

func TestValidate_ServerTLSSANsEnv(t *testing.T) {
	t.Setenv(tlsSANsEnv, "nas.lan, fe80::1%en0, bad name")
	issues := Validate(&Config{}, nil)
	msgs := issueMessages(issues, tlsSANsEnv)
	require.Len(t, msgs, 2)
	assert.Contains(t, msgs[0], `"fe80::1%en0"`)
	assert.Contains(t, msgs[1], `"bad name"`)
}

func TestCheckTLSSANs(t *testing.T) {
	require.NoError(t, CheckTLSSANs([]string{"nas.lan", "[::1]", ""}))
	err := CheckTLSSANs([]string{"nas.lan", "bad name"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `server.tls.sans[1]: invalid entry "bad name"`)
}
