package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/store"
)

const tokenPrefix = "aviary_tok_"
const tokenFile = "token"

// tokenPath returns the path to the stored token file.
func tokenPath() string {
	return filepath.Join(store.DataDir(), tokenFile)
}

// randRead fills token bytes; tests replace it to simulate a failing
// random source.
var randRead = rand.Read

// tokenTempFile is the part of *os.File that writeTokenFile uses.
type tokenTempFile interface {
	Name() string
	WriteString(s string) (int, error)
	Close() error
}

// createTokenTemp creates the temporary file writeTokenFile fills before
// renaming it over the token file; tests replace it to simulate write and
// close failures.
var createTokenTemp = func(dir, pattern string) (tokenTempFile, error) {
	return os.CreateTemp(dir, pattern)
}

// GenerateToken creates a new random token and saves it.
func GenerateToken() (string, error) {
	b := make([]byte, 16)
	if _, err := randRead(b); err != nil {
		return "", fmt.Errorf("generating token: %w", err)
	}
	tok := tokenPrefix + hex.EncodeToString(b)
	if err := writeTokenFile(tokenPath(), tok); err != nil {
		return "", fmt.Errorf("saving token: %w", err)
	}
	return tok, nil
}

// writeTokenFile replaces the token file atomically, so a running server
// reloading it never reads a partly written token. os.CreateTemp already
// creates the file with mode 0600, so the token is never world-readable.
func writeTokenFile(path, tok string) error {
	tmp, err := createTokenTemp(filepath.Dir(path), tokenFile+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath) //nolint:errcheck
	_, writeErr := tmp.WriteString(tok + "\n")
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

// LoadOrGenerateToken loads the stored token or generates a new one.
// Returns the token and a boolean indicating if it was newly generated.
func LoadOrGenerateToken() (string, bool, error) {
	data, err := os.ReadFile(tokenPath())
	if err != nil {
		if !os.IsNotExist(err) {
			return "", false, fmt.Errorf("reading token: %w", err)
		}
	} else {
		tok := strings.TrimSpace(string(data))
		if tok != "" {
			return tok, false, nil
		}
	}
	tok, err := GenerateToken()
	if err != nil {
		return "", false, err
	}
	return tok, true, nil
}

// LoadToken returns the stored token, or an error if none is saved, the
// file is empty, or it cannot be read.
func LoadToken() (string, error) {
	path := tokenPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("no token found: run 'aviary serve' first")
		}
		return "", fmt.Errorf("reading token: %w", err)
	}
	tok := strings.TrimSpace(string(data))
	if tok == "" {
		return "", fmt.Errorf("token file %s is empty: run 'aviary token --new' to generate one", path)
	}
	return tok, nil
}

// liveToken is the token a running server accepts. It follows the token
// file, so `aviary token --new` rotates the token without a restart and the
// old token stops working.
type liveToken struct {
	path string

	mu      sync.Mutex
	tok     string
	modTime time.Time
	size    int64
}

// newLiveToken starts from initial, the token the server was started with,
// and takes the token file's current state as already loaded, so only later
// changes to the file replace it.
func newLiveToken(path, initial string) *liveToken {
	l := &liveToken{path: path, tok: initial}
	if info, err := os.Stat(path); err == nil {
		l.modTime, l.size = info.ModTime(), info.Size()
	}
	return l
}

// Get returns the current token, rereading the token file when it changed.
// A missing, unreadable, or empty file keeps the last token.
func (l *liveToken) Get() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	info, err := os.Stat(l.path)
	if err != nil || (info.ModTime().Equal(l.modTime) && info.Size() == l.size) {
		return l.tok
	}
	data, err := os.ReadFile(l.path)
	if err != nil {
		return l.tok
	}
	l.modTime, l.size = info.ModTime(), info.Size()
	if tok := strings.TrimSpace(string(data)); tok != "" {
		l.tok = tok
	}
	return l.tok
}

// BearerMiddleware enforces token authentication.
//
// Accepts:
//   - Authorization: Bearer <token>
//   - aviary_session cookie
//   - ?token=<token> query param (for APIs like EventSource that cannot set
//     custom headers)
//
// currentToken returns the valid token on each request, so a rotated
// token takes effect at once. When authDisabled reports true
// (server.disable_token_auth), every request is let through without a token.
func BearerMiddleware(currentToken func() string, authDisabled func() bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tokenAuthDisabled(authDisabled) {
			next.ServeHTTP(w, r)
			return
		}
		token := currentToken()
		if token == "" {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// Check Authorization header.
		if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
			if strings.TrimPrefix(auth, "Bearer ") == token {
				next.ServeHTTP(w, r)
				return
			}
		}

		// Check session cookie.
		if cookie, err := r.Cookie("aviary_session"); err == nil {
			if cookie.Value == token {
				next.ServeHTTP(w, r)
				return
			}
		}

		// Check query token (used by EventSource/SSE where custom headers are
		// not available).
		if q := r.URL.Query().Get("token"); q != "" && q == token {
			next.ServeHTTP(w, r)
			return
		}

		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	})
}

// tokenAuthDisabled reports whether token checks are turned off.
func tokenAuthDisabled(authDisabled func() bool) bool {
	return authDisabled != nil && authDisabled()
}

// LoginHandler handles POST /api/login — validates token, sets session cookie.
// When token authentication is disabled, any login succeeds without setting
// a session cookie.
func LoginHandler(currentToken func() string, authDisabled func() bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		if tokenAuthDisabled(authDisabled) {
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprintln(w, `{"ok":true}`)
			return
		}
		// Accept token from JSON body, form value, or Authorization header.
		var submitted string
		if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
			var body struct {
				Token string `json:"token"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
				submitted = body.Token
			}
		}
		if submitted == "" {
			submitted = r.FormValue("token")
		}
		if submitted == "" {
			submitted = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		token := currentToken()
		if token == "" || submitted != token {
			http.Error(w, "Invalid token", http.StatusUnauthorized)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     "aviary_session",
			Value:    token,
			Path:     "/",
			HttpOnly: true,
			Secure:   true,
			SameSite: http.SameSiteStrictMode,
		})
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, `{"ok":true}`)
	}
}

// LogoutHandler handles POST /api/logout — expires the aviary_session cookie.
// The cookie is HttpOnly, so the browser cannot clear it from JavaScript; the
// server has to send the expired cookie back. It needs no authentication:
// clearing a cookie grants nothing.
func LogoutHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     "aviary_session",
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   true,
			SameSite: http.SameSiteStrictMode,
		})
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, `{"ok":true}`)
	}
}

// makeAuthResolver returns a function that resolves "auth:<key>"
// references by looking them up in the file-backed credential store.
func makeAuthResolver() func(string) (string, error) {
	authPath := filepath.Join(store.SubDir(store.DirAuth), "credentials.json")
	return func(ref string) (string, error) {
		st, err := auth.NewFileStore(authPath)
		if err != nil {
			return "", fmt.Errorf("opening auth store: %w", err)
		}
		return auth.Resolve(st, ref)
	}
}
