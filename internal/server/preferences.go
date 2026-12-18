package server

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/lsegal/aviary/internal/store"
)

// maxPreferencesBytes caps a preferences update.
const maxPreferencesBytes = 64 << 10

// The live channel's preference events: the display or navigation
// preferences were saved, for open pages to reload them (#2974).
const (
	wsDisplayPreferences    = "display_preferences_changed"
	wsNavigationPreferences = "navigation_preferences_changed"
)

// preferencesChanged tells open pages that some preferences were saved, so
// a tab or device left open shows the change instead of undoing it with
// its next save (#2974).
var preferencesChanged = func(event string) { wsBroadcast(wsEvent{Type: event}) }

// navPreferencesHandler reads (GET), updates (PUT) or resets (DELETE) the
// web UI's navigation order and visibility (#1003). A PUT saves only the
// lists it names, and an empty list restores that list's default, so two
// devices arranging different lists don't undo each other (#2974).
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
			p.Navigation = mergeNavPreferences(p.Navigation, nav)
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
	if r.Method != http.MethodGet {
		preferencesChanged(wsNavigationPreferences)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(prefs.Navigation)
}

// mergeNavPreferences sets the lists change names over current's: a list
// with keys replaces that list, and an empty one removes it.
func mergeNavPreferences(current, change store.NavPreferences) store.NavPreferences {
	merge := func(current, change map[string][]string) map[string][]string {
		out := map[string][]string{}
		for list, keys := range current {
			out[list] = keys
		}
		for list, keys := range change {
			delete(out, list)
			if kept := cleanKeys(keys); list != "" && len(kept) > 0 {
				out[list] = kept
			}
		}
		return out
	}
	return cleanNavPreferences(store.NavPreferences{
		Order:  merge(current.Order, change.Order),
		Hidden: merge(current.Hidden, change.Hidden),
	})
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

// displayPreferencesChange is a PUT's change to the display preferences:
// only the fields it sets are saved (#2974).
type displayPreferencesChange struct {
	Theme     *string `json:"theme"`
	TextSize  *string `json:"textSize"`
	ToolCalls *string `json:"toolCalls"`
}

// displayPreferencesHandler reads (GET), updates (PUT) or resets (DELETE)
// the web UI's display preferences: its theme, text size and tool-call
// display (#1093, #2720). A PUT saves only the fields it sets, so a tab or
// device left open doesn't undo a change made elsewhere (#2974).
func displayPreferencesHandler(w http.ResponseWriter, r *http.Request) {
	var (
		prefs *store.Preferences
		err   error
	)
	switch r.Method {
	case http.MethodGet:
		prefs, err = store.ReadPreferences()
	case http.MethodPut:
		var change displayPreferencesChange
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPreferencesBytes)).Decode(&change); err != nil {
			http.Error(w, "invalid display preferences", http.StatusBadRequest)
			return
		}
		prefs, err = store.UpdatePreferences(func(p *store.Preferences) {
			p.Display = cleanDisplayPreferences(mergeDisplayPreferences(p.Display, change))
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
	if r.Method != http.MethodGet {
		preferencesChanged(wsDisplayPreferences)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(prefs.Display)
}

// mergeDisplayPreferences sets the fields change sets over current's.
func mergeDisplayPreferences(current store.DisplayPreferences, change displayPreferencesChange) store.DisplayPreferences {
	for _, f := range []struct {
		to   *string
		from *string
	}{
		{&current.Theme, change.Theme},
		{&current.TextSize, change.TextSize},
		{&current.ToolCalls, change.ToolCalls},
	} {
		if f.from != nil {
			*f.to = *f.from
		}
	}
	return current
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
