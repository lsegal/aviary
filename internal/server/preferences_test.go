package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/store"
)

func navRequest(t *testing.T, method, body string) (int, store.NavPreferences) {
	t.Helper()
	rec := httptest.NewRecorder()
	navPreferencesHandler(rec, httptest.NewRequest(method, "/api/preferences/navigation", strings.NewReader(body)))
	var nav store.NavPreferences
	if rec.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &nav))
	}
	return rec.Code, nav
}

func TestNavPreferencesHandler_SaveReadReset(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })

	code, nav := navRequest(t, http.MethodGet, "")
	require.Equal(t, http.StatusOK, code)
	assert.Empty(t, nav.Order)

	code, _ = navRequest(t, http.MethodPut, `{"order":{"agentPages":["tasks","chat","tasks",""],"empty":[]},"hidden":{"systemPages":["logs"]}}`)
	require.Equal(t, http.StatusOK, code)

	code, nav = navRequest(t, http.MethodGet, "")
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, map[string][]string{"agentPages": {"tasks", "chat"}}, nav.Order)
	assert.Equal(t, map[string][]string{"systemPages": {"logs"}}, nav.Hidden)

	code, nav = navRequest(t, http.MethodDelete, "")
	require.Equal(t, http.StatusOK, code)
	assert.Empty(t, nav.Order)
	assert.Empty(t, nav.Hidden)

	code, nav = navRequest(t, http.MethodGet, "")
	require.Equal(t, http.StatusOK, code)
	assert.Empty(t, nav.Order)
}

func TestNavPreferencesHandler_RejectsBadInput(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })

	code, _ := navRequest(t, http.MethodPut, `{"order":`)
	assert.Equal(t, http.StatusBadRequest, code)
	code, _ = navRequest(t, http.MethodPost, `{}`)
	assert.Equal(t, http.StatusMethodNotAllowed, code)
}

func displayRequest(t *testing.T, method, body string) (int, store.DisplayPreferences) {
	t.Helper()
	rec := httptest.NewRecorder()
	displayPreferencesHandler(rec, httptest.NewRequest(method, "/api/preferences/display", strings.NewReader(body)))
	var display store.DisplayPreferences
	if rec.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &display))
	}
	return rec.Code, display
}

func TestDisplayPreferencesHandler_SaveReadReset(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })

	code, display := displayRequest(t, http.MethodGet, "")
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, store.DisplayPreferences{}, display)

	navRequest(t, http.MethodPut, `{"hidden":{"systemPages":["logs"]}}`)
	code, _ = displayRequest(t, http.MethodPut, `{"theme":"dark","textSize":"xlarge","toolCalls":"compact"}`)
	require.Equal(t, http.StatusOK, code)

	code, display = displayRequest(t, http.MethodGet, "")
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, store.DisplayPreferences{Theme: "dark", TextSize: "xlarge", ToolCalls: "compact"}, display)
	_, nav := navRequest(t, http.MethodGet, "")
	assert.Equal(t, map[string][]string{"systemPages": {"logs"}}, nav.Hidden, "display updates keep navigation")

	code, display = displayRequest(t, http.MethodDelete, "")
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, store.DisplayPreferences{}, display)
	_, nav = navRequest(t, http.MethodGet, "")
	assert.Equal(t, map[string][]string{"systemPages": {"logs"}}, nav.Hidden, "display reset keeps navigation")
}

func TestDisplayPreferencesHandler_DropsUnknownValues(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })

	code, display := displayRequest(t, http.MethodPut, `{"theme":"sepia","textSize":"huge","toolCalls":"chatty"}`)
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, store.DisplayPreferences{}, display)

	code, _ = displayRequest(t, http.MethodPut, `{"theme":`)
	assert.Equal(t, http.StatusBadRequest, code)
	code, _ = displayRequest(t, http.MethodPost, `{}`)
	assert.Equal(t, http.StatusMethodNotAllowed, code)
}

func sidebarOrderRequest(t *testing.T, method, body string) (int, map[string][]string) {
	t.Helper()
	rec := httptest.NewRecorder()
	sidebarOrderHandler(rec, httptest.NewRequest(method, "/api/preferences/sidebar-order", strings.NewReader(body)))
	var order map[string][]string
	if rec.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &order))
	}
	return rec.Code, order
}

func TestSidebarOrderHandler_SaveReadReset(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })

	code, order := sidebarOrderRequest(t, http.MethodGet, "")
	require.Equal(t, http.StatusOK, code)
	assert.Empty(t, order)

	code, _ = sidebarOrderRequest(t, http.MethodPut, `{"section":"projects:main","order":["b","a","b",""]}`)
	require.Equal(t, http.StatusOK, code)
	code, _ = sidebarOrderRequest(t, http.MethodPut, `{"section":"chats:main","order":["2","1"]}`)
	require.Equal(t, http.StatusOK, code)

	code, order = sidebarOrderRequest(t, http.MethodGet, "")
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, map[string][]string{"projects:main": {"b", "a"}, "chats:main": {"2", "1"}}, order)

	// An empty order resets only its own section.
	code, order = sidebarOrderRequest(t, http.MethodPut, `{"section":"projects:main","order":[]}`)
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, map[string][]string{"chats:main": {"2", "1"}}, order)

	// Saving the order leaves the other preferences alone.
	code, _ = navRequest(t, http.MethodPut, `{"order":{"agentPages":["tasks"]}}`)
	require.Equal(t, http.StatusOK, code)
	_, order = sidebarOrderRequest(t, http.MethodGet, "")
	assert.Equal(t, map[string][]string{"chats:main": {"2", "1"}}, order)

	code, order = sidebarOrderRequest(t, http.MethodDelete, "")
	require.Equal(t, http.StatusOK, code)
	assert.Empty(t, order)
	_, nav := navRequest(t, http.MethodGet, "")
	assert.Equal(t, map[string][]string{"agentPages": {"tasks"}}, nav.Order)
}

func TestSidebarOrderHandler_RejectsBadInput(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })

	code, _ := sidebarOrderRequest(t, http.MethodPut, `{"section":`)
	assert.Equal(t, http.StatusBadRequest, code)
	code, _ = sidebarOrderRequest(t, http.MethodPut, `{"order":["a"]}`)
	assert.Equal(t, http.StatusBadRequest, code)
	code, _ = sidebarOrderRequest(t, http.MethodPost, `{}`)
	assert.Equal(t, http.StatusMethodNotAllowed, code)
}

// preferencesStoreFailures sets up stores whose preferences can't be loaded
// or saved, with the methods that fail on each.
var preferencesStoreFailures = map[string]struct {
	setup   func(t *testing.T)
	methods []string
}{
	// Every request loads the stored preferences first.
	"corrupt file": {
		setup: func(t *testing.T) {
			store.SetDataDir(t.TempDir())
			require.NoError(t, os.WriteFile(store.PreferencesPath(), []byte("{not json"), 0o600))
		},
		methods: []string{http.MethodGet, http.MethodPut, http.MethodDelete},
	},
	// Only writes need the data dir to be a directory; a read through a file
	// is "not found" on Windows, so GET isn't checked here.
	"data dir is a file": {
		setup: func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "data")
			require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))
			store.SetDataDir(file)
		},
		methods: []string{http.MethodPut, http.MethodDelete},
	},
}

func TestPreferencesHandlers_StoreFailures(t *testing.T) {
	handlers := map[string]struct {
		handler http.HandlerFunc
		put     string
	}{
		"navigation":    {navPreferencesHandler, `{"order":{"agentPages":["tasks"]}}`},
		"display":       {displayPreferencesHandler, `{"theme":"dark"}`},
		"sidebar order": {sidebarOrderHandler, `{"section":"projects:main","order":["a"]}`},
	}
	for storeName, failure := range preferencesStoreFailures {
		for handlerName, h := range handlers {
			for _, method := range failure.methods {
				t.Run(storeName+"/"+handlerName+"/"+method, func(t *testing.T) {
					t.Cleanup(func() { store.SetDataDir("") })
					failure.setup(t)
					before, _ := os.ReadFile(store.PreferencesPath())

					rec := httptest.NewRecorder()
					h.handler(rec, httptest.NewRequest(method, "/api/preferences", strings.NewReader(h.put)))

					assert.Equal(t, http.StatusInternalServerError, rec.Code)
					assert.NotEmpty(t, strings.TrimSpace(rec.Body.String()), "the store error is reported")
					assert.NotContains(t, rec.Header().Get("Content-Type"), "application/json")
					after, _ := os.ReadFile(store.PreferencesPath())
					assert.Equal(t, before, after, "a failed request leaves the stored preferences alone")
				})
			}
		}
	}
}

func TestPreferencesHandlers_RejectUnsupportedMethods(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })

	for name, handler := range map[string]http.HandlerFunc{
		"navigation":    navPreferencesHandler,
		"display":       displayPreferencesHandler,
		"sidebar order": sidebarOrderHandler,
	} {
		for _, method := range []string{http.MethodPost, http.MethodPatch, http.MethodHead} {
			rec := httptest.NewRecorder()
			handler(rec, httptest.NewRequest(method, "/api/preferences", strings.NewReader(`{}`)))
			assert.Equal(t, http.StatusMethodNotAllowed, rec.Code, "%s %s", name, method)
		}
	}
	_, statErr := os.Stat(store.PreferencesPath())
	assert.True(t, os.IsNotExist(statErr), "rejected methods write nothing")
}
