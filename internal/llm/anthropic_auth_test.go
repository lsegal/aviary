package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setStaleAnthropicEnv sets every credential variable the SDK would read on
// its own, so tests prove the configured credential is the only one sent.
func setStaleAnthropicEnv(t *testing.T) {
	t.Helper()
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-api03-stale-env-key")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "sk-ant-oat01-stale-env-token")
}

func TestAnthropicAPIKeyProvider_IgnoresEnvironmentCredentials(t *testing.T) {
	// The SDK applies ANTHROPIC_AUTH_TOKEN when ANTHROPIC_API_KEY is unset,
	// which would add Authorization: Bearer next to x-api-key.
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "sk-ant-oat01-stale-env-token")
	got := streamAnthropicCapture(t, func() *AnthropicProvider {
		return NewAnthropicProvider("  sk-ant-api03-configured\n", "claude-opus-5-5")
	})

	assert.Equal(t, "sk-ant-api03-configured", got.header.Get("X-Api-Key"))
	assert.Empty(t, got.header.Get("Authorization"))
	assert.Equal(t, "2023-06-01", got.header.Get("Anthropic-Version"))
}

func TestAnthropicOAuthProvider_IgnoresEnvironmentCredentials(t *testing.T) {
	setStaleAnthropicEnv(t)
	got := streamAnthropicCapture(t, func() *AnthropicProvider {
		return NewAnthropicOAuthProvider("oauth-token", "claude-opus-5-5")
	})

	assert.Equal(t, "Bearer oauth-token", got.header.Get("Authorization"))
	assert.Empty(t, got.header.Get("X-Api-Key"))
	assert.Contains(t, got.header.Get("Anthropic-Beta"), "oauth-2025-04-20")
	assert.Equal(t, "2023-06-01", got.header.Get("Anthropic-Version"))
}

func TestAnthropicProvider_OAuthTokenAsAPIKeyUsesBearer(t *testing.T) {
	got := streamAnthropicCapture(t, func() *AnthropicProvider {
		p := NewAnthropicProvider("sk-ant-oat01-setup-token", "claude-opus-5-5")
		assert.True(t, p.oauth)
		return p
	})

	assert.Equal(t, "Bearer sk-ant-oat01-setup-token", got.header.Get("Authorization"))
	assert.Empty(t, got.header.Get("X-Api-Key"))
	assert.Contains(t, got.header.Get("Anthropic-Beta"), "oauth-2025-04-20")
}

func TestFactoryAnthropicCredentialResolution(t *testing.T) {
	fresh := oauthTokenJSON("at-fresh", "rt", time.Now().Add(time.Hour))
	expired := oauthTokenJSON("at-expired", "rt", time.Now().Add(-time.Hour))

	cases := []struct {
		name      string
		creds     map[string]string
		wantOAuth bool
		wantErr   string
	}{
		{name: "api key only", creds: map[string]string{"auth:anthropic:default": " sk-ant-api03-k "}},
		{name: "fresh oauth wins over api key", creds: map[string]string{"auth:anthropic:oauth": fresh, "auth:anthropic:default": "sk-ant-api03-k"}, wantOAuth: true},
		{name: "unrefreshable oauth yields to api key", creds: map[string]string{"auth:anthropic:oauth": expired, "auth:anthropic:default": "sk-ant-api03-k"}},
		{name: "unrefreshable oauth without api key", creds: map[string]string{"auth:anthropic:oauth": expired}, wantOAuth: true},
		{name: "oauth token stored as api key", creds: map[string]string{"auth:anthropic:default": "sk-ant-oat01-t"}, wantOAuth: true},
		{name: "blank api key", creds: map[string]string{"auth:anthropic:default": "  "}, wantErr: "no API key configured"},
		{name: "nothing configured", creds: map[string]string{}, wantErr: "anthropic auth: missing"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setStaleAnthropicEnv(t)
			refreshServer(t, http.StatusBadRequest, "")
			f := NewFactory(func(ref string) (string, error) {
				v, ok := tc.creds[ref]
				if !ok {
					return "", errors.New("missing")
				}
				return v, nil
			}, nil)

			p, err := f.ForModel("anthropic/claude-sonnet-5-5")
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			ap, ok := p.(*AnthropicProvider)
			require.True(t, ok, "got %T", p)
			assert.Equal(t, tc.wantOAuth, ap.oauth)
		})
	}
}

func anthropicErrorServer(t *testing.T, status int, body string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Anthropic-Workspace-Id", "wrkspc_test")
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL)
}

func streamError(t *testing.T, p *AnthropicProvider) error {
	t.Helper()
	ch, err := p.Stream(context.Background(), Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}})
	require.NoError(t, err)
	for ev := range ch {
		if ev.Type == EventTypeError {
			return ev.Error
		}
	}
	t.Fatal("stream ended without an error")
	return nil
}

func TestAnthropicProvider_AuthErrorsNameTheCause(t *testing.T) {
	const invalidKey = `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`
	const invalidOAuth = `{"type":"error","error":{"type":"authentication_error","message":"OAuth access token is invalid."}}`
	const oauthUnsupported = `{"type":"error","error":{"type":"authentication_error","message":"OAuth authentication is currently not supported."}}`
	const forbidden = `{"type":"error","error":{"type":"permission_error","message":"forbidden"}}`

	cases := []struct {
		name   string
		oauth  bool
		status int
		body   string
		want   string
	}{
		{name: "rejected api key", status: http.StatusUnauthorized, body: invalidKey, want: "configured Anthropic API key was rejected"},
		{name: "invalid oauth token", oauth: true, status: http.StatusUnauthorized, body: invalidOAuth, want: "OAuth token is invalid or expired"},
		{name: "oauth not accepted", oauth: true, status: http.StatusUnauthorized, body: oauthUnsupported, want: "OAuth token not accepted on this endpoint"},
		{name: "workspace without model", status: http.StatusForbidden, body: forbidden, want: `workspace wrkspc_test without access to model "claude-opus-5-5"`},
		{name: "oauth without model", oauth: true, status: http.StatusForbidden, body: forbidden, want: `does not grant access to model "claude-opus-5-5"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			anthropicErrorServer(t, tc.status, tc.body)
			p := NewAnthropicProvider("sk-ant-api03-k", "claude-opus-5-5")
			if tc.oauth {
				p = NewAnthropicOAuthProvider("oauth-token", "claude-opus-5-5")
			}
			err := streamError(t, p)

			assert.Contains(t, err.Error(), tc.want)
			assert.NotContains(t, err.Error(), "sk-ant-api03-k")
			var authErr *AnthropicAuthError
			require.True(t, errors.As(err, &authErr), "want *AnthropicAuthError, got %T", err)
			var apiErr *anthropic.Error
			require.True(t, errors.As(err, &apiErr))
			assert.Equal(t, tc.status, apiErr.StatusCode)
		})
	}
}

func TestAnthropicProvider_PingAuthErrorNamesTheCause(t *testing.T) {
	anthropicErrorServer(t, http.StatusUnauthorized, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
	err := NewAnthropicProvider("sk-ant-api03-k", "claude-opus-5-5").Ping(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "configured Anthropic API key was rejected")
}

func TestAnthropicProvider_NonAuthErrorsPassThrough(t *testing.T) {
	anthropicErrorServer(t, http.StatusBadRequest, `{"type":"error","error":{"type":"invalid_request_error","message":"bad"}}`)
	err := streamError(t, NewAnthropicProvider("sk-ant-api03-k", "claude-opus-5-5"))
	var authErr *AnthropicAuthError
	assert.False(t, errors.As(err, &authErr))
	assert.Contains(t, err.Error(), "invalid_request_error")
}
