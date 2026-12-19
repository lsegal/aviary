// Package models exposes the catalog of supported model identifiers: a
// downloaded copy cached in the config dir when one is valid, otherwise the
// copy embedded at build time.
package models

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync/atomic"
)

//go:embed catalog.json
var catalogJSON []byte

// Entry describes a supported API model and its key token/modal capability limits.
type Entry struct {
	ID                 string `json:"id"`
	InputTokens        int    `json:"input_tokens"`
	OutputTokens       int    `json:"output_tokens"`
	SupportsImageInput bool   `json:"supports_image_input"`
	// InputCostPerMTok and OutputCostPerMTok are the model's USD price per
	// million input and output tokens, when known.
	InputCostPerMTok  float64 `json:"input_cost_per_mtok,omitempty"`
	OutputCostPerMTok float64 `json:"output_cost_per_mtok,omitempty"`
}

// embeddedModels is the catalog compiled into the binary.
var embeddedModels []Entry

// current is the catalog being served: embeddedModels, or a valid
// downloaded catalog once one is loaded.
var current atomic.Pointer[[]Entry]

func init() {
	embeddedModels = mustParseCatalog(catalogJSON)
	current.Store(&embeddedModels)
}

// mustParseCatalog parses the embedded catalog, panicking when it is invalid
// so a broken build fails at startup instead of serving no models.
func mustParseCatalog(data []byte) []Entry {
	entries, err := ParseCatalog(data)
	if err != nil {
		panic(fmt.Errorf("loading model catalog: %w", err))
	}
	return entries
}

// catalog returns the catalog being served. Callers must not modify it.
func catalog() []Entry { return *current.Load() }

// ParseCatalog parses and validates catalog JSON in the embedded catalog's
// schema: a non-empty array of entries, each with a provider/model ID.
func ParseCatalog(data []byte) ([]Entry, error) {
	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("parsing model catalog: %w", err)
	}
	if len(entries) == 0 {
		return nil, errors.New("model catalog is empty")
	}
	for i, entry := range entries {
		if ProviderOf(entry.ID) == "" || strings.HasSuffix(strings.TrimSpace(entry.ID), "/") {
			return nil, fmt.Errorf("model catalog entry %d has invalid id %q", i, entry.ID)
		}
	}
	return entries, nil
}

// UseCatalog serves entries in place of the current catalog.
func UseCatalog(entries []Entry) {
	cp := slices.Clone(entries)
	current.Store(&cp)
}

// UseEmbeddedCatalog serves the catalog embedded at build time.
func UseEmbeddedCatalog() { current.Store(&embeddedModels) }

// LoadCachedCatalog serves the catalog cached at path when it exists and is
// valid. On any error the catalog being served is left unchanged.
func LoadCachedCatalog(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	entries, err := ParseCatalog(data)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	UseCatalog(entries)
	return nil
}

// List returns the supported provider/model pairs in catalog order.
func List() []string {
	models := catalog()
	out := make([]string, len(models))
	for i, model := range models {
		out[i] = model.ID
	}
	return out
}

// Entries returns the structured model catalog in catalog order.
func Entries() []Entry {
	return slices.Clone(catalog())
}

// Providers returns the unique provider names in first-seen order.
func Providers() []string {
	seen := map[string]struct{}{}
	models := catalog()
	out := make([]string, 0, len(models))
	for _, model := range models {
		provider := ProviderOf(model.ID)
		if provider == "" {
			continue
		}
		if _, ok := seen[provider]; ok {
			continue
		}
		seen[provider] = struct{}{}
		out = append(out, provider)
	}
	return out
}

// FilterByProvider returns provider/model pairs for the requested provider.
func FilterByProvider(provider string) []string {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return List()
	}
	models := catalog()
	out := make([]string, 0, len(models))
	for _, model := range models {
		if ProviderOf(model.ID) == provider {
			out = append(out, model.ID)
		}
	}
	return out
}

// EntriesByProvider returns structured catalog entries for the requested provider.
func EntriesByProvider(provider string) []Entry {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return Entries()
	}
	models := catalog()
	out := make([]Entry, 0, len(models))
	for _, model := range models {
		if ProviderOf(model.ID) == provider {
			out = append(out, model)
		}
	}
	return out
}

// Lookup returns the model entry for the provided model identifier.
func Lookup(id string) (Entry, bool) {
	id = strings.TrimSpace(id)
	for _, model := range catalog() {
		if model.ID == id {
			return model, true
		}
	}
	return Entry{}, false
}

// ProviderOf extracts the provider prefix from a provider/model identifier.
func ProviderOf(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return ""
	}
	if idx := strings.Index(model, "/"); idx > 0 {
		return model[:idx]
	}
	return ""
}

// HasProvider reports whether the provider exists in the catalog.
func HasProvider(provider string) bool {
	return slices.Contains(Providers(), strings.TrimSpace(provider))
}
