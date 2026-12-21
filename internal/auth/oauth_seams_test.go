package auth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errRandFailed = errors.New("entropy unavailable")

// failRandReadAfter makes randRead succeed n times and then fail.
func failRandReadAfter(t *testing.T, n int) {
	t.Helper()
	orig := randRead
	calls := 0
	randRead = func(b []byte) (int, error) {
		calls++
		if calls > n {
			return 0, errRandFailed
		}
		return orig(b)
	}
	t.Cleanup(func() { randRead = orig })
}

func setBrowserLoginTTL(t *testing.T, d time.Duration) {
	t.Helper()
	orig := browserLoginTTL
	browserLoginTTL = d
	t.Cleanup(func() { browserLoginTTL = orig })
}

func TestGeneratePKCE_RandFailure(t *testing.T) {
	failRandReadAfter(t, 0)
	_, err := GeneratePKCE()
	assert.ErrorIs(t, err, errRandFailed)
	assert.ErrorContains(t, err, "generating PKCE verifier")
}

func TestStartBrowserLogin_RandFailures(t *testing.T) {
	t.Run("PKCE verifier", func(t *testing.T) {
		failRandReadAfter(t, 0)
		_, err := StartOpenAILogin()
		assert.ErrorContains(t, err, "generating PKCE verifier")
	})
	t.Run("OAuth state", func(t *testing.T) {
		failRandReadAfter(t, 1)
		_, err := StartOpenAILogin()
		assert.ErrorIs(t, err, errRandFailed)
		assert.ErrorContains(t, err, "generating OAuth state")
	})
	_, ok := getPendingBrowserLogin("openai")
	assert.False(t, ok, "a failed start must not leave a pending flow")
}

func TestGitHubLogin_PKCEFailure(t *testing.T) {
	t.Setenv("GITHUB_OAUTH_CLIENT_ID", "client")
	failRandReadAfter(t, 0)
	_, err := GitHubLogin(context.Background())
	assert.ErrorContains(t, err, "generating PKCE verifier")
}

func TestBrowserLogins_TimeOut(t *testing.T) {
	tests := []struct {
		provider string
		port     int
		login    func(context.Context) (*OAuthToken, error)
	}{
		{"openai", OpenAICallbackPort, OpenAILogin},
		{"gemini", GeminiCallbackPort, GeminiLogin},
	}
	for _, tt := range tests {
		t.Run(tt.provider, func(t *testing.T) {
			requireFreePort(t, tt.port)
			withoutBrowser(t)
			setBrowserLoginTTL(t, 50*time.Millisecond)
			releaseBrowserLoginOnCleanup(t, tt.provider, tt.port)

			tok, err := tt.login(context.Background())
			assert.Nil(t, tok)
			assert.EqualError(t, err, tt.provider+" OAuth login timed out after 50ms")
			_, ok := getPendingBrowserLogin(tt.provider)
			assert.False(t, ok, "a finished login must be cleared")
		})
	}
}

// TestTokenRequests_NilContext covers the request-construction failure every
// token call reports instead of sending a request.
func TestTokenRequests_NilContext(t *testing.T) {
	var nilCtx context.Context
	calls := map[string]func() error{
		"AnthropicExchange": func() error { _, err := AnthropicExchange(nilCtx, "code", "verifier"); return err },
		"AnthropicRefresh":  func() error { _, err := AnthropicRefresh(nilCtx, "refresh"); return err },
		"openAIExchange":    func() error { _, err := openAIExchange(nilCtx, "code", "verifier", "uri"); return err },
		"OpenAIRefresh":     func() error { _, err := OpenAIRefresh(nilCtx, "refresh"); return err },
		"GitHubExchange":    func() error { _, err := GitHubExchange(nilCtx, "code", "verifier", "uri", "client"); return err },
		"geminiExchange":    func() error { _, err := geminiExchange(nilCtx, "code", "verifier", "uri"); return err },
		"GeminiRefresh":     func() error { _, err := GeminiRefresh(nilCtx, "refresh"); return err },
		"CopilotDeviceCode": func() error { _, err := CopilotDeviceCode(nilCtx); return err },
		"CopilotTokenExchange": func() error {
			_, _, err := CopilotTokenExchange(nilCtx, "gho")
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			assert.ErrorContains(t, call(), "nil Context")
		})
	}
}

func TestReadGHHostsToken_ScanError(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeGHHosts(t, home, "github.com:\n    oauth_token: "+strings.Repeat("x", 128*1024)+"\n")
	_, err := readGHHostsToken()
	assert.ErrorContains(t, err, "token too long")
}

func TestCopilotPollDevice_SlowDownAndTransportError(t *testing.T) {
	orig := copilotPollUnit
	copilotPollUnit = 10 * time.Millisecond
	t.Cleanup(func() { copilotPollUnit = orig })

	t.Run("slow_down backs off and keeps polling", func(t *testing.T) {
		var mu sync.Mutex
		var times []time.Time
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			mu.Lock()
			times = append(times, time.Now())
			n := len(times)
			mu.Unlock()
			if n == 1 {
				_, _ = io.WriteString(w, `{"error":"slow_down"}`)
				return
			}
			_, _ = io.WriteString(w, `{"access_token":"gho_slow"}`)
		}))
		defer srv.Close()
		patchDefaultClient(t, srv)

		tok, err := CopilotPollDevice(context.Background(), &CopilotDeviceState{DeviceCode: "dev", Interval: 1, ExpiresIn: 60})
		require.NoError(t, err)
		assert.Equal(t, "gho_slow", tok.AccessToken)
		mu.Lock()
		defer mu.Unlock()
		require.Len(t, times, 2)
		// The interval grows from 1 to 6 poll units after slow_down.
		assert.GreaterOrEqual(t, times[1].Sub(times[0]), 5*copilotPollUnit)
	})

	t.Run("transport error", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		patchDefaultClient(t, srv)
		srv.Close()

		_, err := CopilotPollDevice(context.Background(), &CopilotDeviceState{DeviceCode: "dev", Interval: 1, ExpiresIn: 60})
		assert.ErrorContains(t, err, "copilot device poll:")
	})
}

func TestOpenBrowser_PlatformLaunchers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake browser launchers are shell scripts")
	}
	tests := []struct {
		goos     string
		launcher string
		wantArgs string
	}{
		{"windows", "rundll32", "url.dll,FileProtocolHandler https://example.com/?a=1&b=2"},
		{"darwin", "open", "https://example.com/?a=1&b=2"},
		{"linux", "xdg-open", "https://example.com/?a=1&b=2"},
	}
	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			orig := goos
			goos = tt.goos
			t.Cleanup(func() { goos = orig })

			dir := t.TempDir()
			out := filepath.Join(t.TempDir(), "args")
			script := "#!/bin/sh\nprintf '%s' \"$*\" > \"$AVIARY_TEST_BROWSER_OUT\"\n"
			require.NoError(t, os.WriteFile(filepath.Join(dir, tt.launcher), []byte(script), 0o755))
			t.Setenv("PATH", dir)
			t.Setenv("AVIARY_TEST_BROWSER_OUT", out)

			require.NoError(t, OpenBrowser("https://example.com/?a=1&b=2"))
			assert.Equal(t, tt.wantArgs, readOpenedURL(t, out))
		})
	}
}
