package server

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/lsegal/aviary/internal/store"
)

// maxPreferencesBytes caps a preferences update.
const maxPreferencesBytes = 64 << 10

// navPreferencesHandler reads (GET), replaces (PUT) or resets (DELETE) the
// web UI's navigation order and visibility (#1003).
func navPreferencesHandler(w http.ResponseWriter, r *http.Request) {
	var (
		prefs *store.Preferences
		err   error
	)
	switch r.Method {
	case http.MethodGet:
		prefs, err = store.ReadPreferences()
	case http.MethodPut:
		var nav store.NavPreferences
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPreferencesBytes)).Decode(&nav); err != nil {
			http.Error(w, "invalid navigation preferences", http.StatusBadRequest)
			return
		}
		prefs, err = store.UpdatePreferences(func(p *store.Preferences) {
			p.Navigation = cleanNavPreferences(nav)
		})
	case http.MethodDelete:
		prefs, err = store.UpdatePreferences(func(p *store.Preferences) {
			p.Navigation = cleanNavPreferences(store.NavPreferences{})
		})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err != nil {
		slog.Warn("server: navigation preferences", "err", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(prefs.Navigation)
}

// cleanNavPreferences drops empty lists and duplicate or empty keys.
func cleanNavPreferences(nav store.NavPreferences) store.NavPreferences {
	clean := func(in map[string][]string) map[string][]string {
		out := map[string][]string{}
		for list, keys := range in {
			if kept := cleanKeys(keys); list != "" && len(kept) > 0 {
				out[list] = kept
			}
		}
		return out
	}
	return store.NavPreferences{Order: clean(nav.Order), Hidden: clean(nav.Hidden)}
}

// cleanKeys drops duplicate and empty keys, keeping the first of each.
func cleanKeys(keys []string) []string {
	seen := map[string]bool{}
	var kept []string
	for _, k := range keys {
		if k != "" && !seen[k] {
			seen[k] = true
			kept = append(kept, k)
		}
	}
	return kept
}

// sidebarOrderUpdate saves one sidebar section's item order; an empty
// Order restores the section's default order.
type sidebarOrderUpdate struct {
	Section string   `json:"section"`
	Order   []string `json:"order"`
}

// sidebarOrderHandler reads (GET) the order of the items inside each sidebar
// section, saves one section's order (PUT), or resets every section (DELETE)
// (#2102). Saving one section at a time keeps two devices arranging
// different sections from undoing each other.
func sidebarOrderHandler(w http.ResponseWriter, r *http.Request) {
	var (
		prefs *store.Preferences
		err   error
	)
	switch r.Method {
	case http.MethodGet:
		prefs, err = store.ReadPreferences()
	case http.MethodPut:
		var update sidebarOrderUpdate
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPreferencesBytes)).Decode(&update); err != nil || update.Section == "" {
			http.Error(w, "invalid sidebar order", http.StatusBadRequest)
			return
		}
		prefs, err = store.UpdatePreferences(func(p *store.Preferences) {
			keys := cleanKeys(update.Order)
			if len(keys) == 0 {
				delete(p.SidebarOrder, update.Section)
				return
			}
			if p.SidebarOrder == nil {
				p.SidebarOrder = map[string][]string{}
			}
			p.SidebarOrder[update.Section] = keys
		})
	case http.MethodDelete:
		prefs, err = store.UpdatePreferences(func(p *store.Preferences) {
			p.SidebarOrder = nil
		})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err != nil {
		slog.Warn("server: sidebar order", "err", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	order := prefs.SidebarOrder
	if order == nil {
		order = map[string][]string{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(order)
}

// displayThemes, displayTextSizes and displayToolCalls are the display
// options the web UI offers (#1093, #2720).
var (
	displayThemes    = map[string]bool{"light": true, "dark": true, "system": true}
	displayTextSizes = map[string]bool{"small": true, "default": true, "large": true, "xlarge": true}
	displayToolCalls = map[string]bool{"verbose": true, "compact": true}
)

// displayPreferencesHandler reads (GET), replaces (PUT) or resets (DELETE)
// the web UI's display preferences: its theme, text size and tool-call
// display (#1093, #2720).
func displayPreferencesHandler(w http.ResponseWriter, r *http.Request) {
	var (
		prefs *store.Preferences
		err   error
	)
	switch r.Method {
	case http.MethodGet:
		prefs, err = store.ReadPreferences()
	case http.MethodPut:
		var display store.DisplayPreferences
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPreferencesBytes)).Decode(&display); err != nil {
			http.Error(w, "invalid display preferences", http.StatusBadRequest)
			return
		}
		prefs, err = store.UpdatePreferences(func(p *store.Preferences) {
			p.Display = cleanDisplayPreferences(display)
		})
	case http.MethodDelete:
		prefs, err = store.UpdatePreferences(func(p *store.Preferences) {
			p.Display = store.DisplayPreferences{}
		})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err != nil {
		slog.Warn("server: display preferences", "err", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(prefs.Display)
}

// cleanDisplayPreferences drops values the web UI doesn't offer, so they
// fall back to the defaults.
func cleanDisplayPreferences(display store.DisplayPreferences) store.DisplayPreferences {
	if !displayThemes[display.Theme] {
		display.Theme = ""
	}
	if !displayTextSizes[display.TextSize] {
		display.TextSize = ""
	}
	if !displayToolCalls[display.ToolCalls] {
		display.ToolCalls = ""
	}
	return display
}
