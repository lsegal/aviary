package models

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/lsegal/aviary/internal/clidefs"
)

func TestProviders(t *testing.T) {
	assert.Equal(t, []string{"google", "google-gemini", "anthropic", "openai", "openai-codex", "github-copilot", "meta"}, Providers())
}

func TestFilterByProvider(t *testing.T) {
	openai := FilterByProvider("openai")
	assert.NotEmpty(t, openai)
	for _, model := range openai {
		assert.Equal(t, "openai", ProviderOf(model))
	}
	assert.Empty(t, FilterByProvider("does-not-exist"))
}

func TestListReturnsCopy(t *testing.T) {
	list := List()
	list[0] = "mutated"
	assert.NotEqual(t, "mutated", List()[0])
}

func TestEntriesExposeMetadata(t *testing.T) {
	entry, ok := Lookup("openai/gpt-5.5")
	assert.True(t, ok)
	assert.Equal(t, 1050000, entry.InputTokens)
	assert.Equal(t, 128000, entry.OutputTokens)
	assert.True(t, entry.SupportsImageInput)
}

func TestEntriesReturnsCopy(t *testing.T) {
	entries := Entries()
	entries[0].ID = "mutated"
	assert.NotEqual(t, "mutated", Entries()[0].ID)
}

// catalogLineup pins one provider's catalog entries: the exact ordered IDs,
// each entry's token limits and image input, and how the provider is billed.
type catalogLineup struct {
	provider string
	ids      []string
	// absent lists retired IDs that must no longer resolve, with the reason.
	absent map[string]string
	// input and output are the token limits every entry has unless limits
	// overrides them as {input, output}.
	input, output int
	limits        map[string][2]int
	images        bool
	// subscription providers are billed by subscription and carry no
	// per-token price; every other provider prices every entry.
	subscription bool
	// prices pins exact {input, output} USD per million tokens by ID.
	prices map[string][2]float64
}

var catalogLineups = []catalogLineup{
	{
		provider: "google",
		// The Gemini API key models (#2802): shut-down and deprecated models
		// stay out, and every entry carries the exact 1,048,576 / 65,536 token
		// limits Google documents.
		ids: []string{
			"google/gemini-2.5-flash-lite",
			"google/gemini-3-flash-preview",
			"google/gemini-3.1-flash-lite",
			"google/gemini-3.1-pro-preview",
			"google/gemini-3.5-flash-lite",
			"google/gemini-3.6-flash",
			"google/gemini-3.8-flash",
			"google/gemini-4-hydrogen",
			"google/gemini-4-neon",
			"google/gemini-4-carbon",
			"google/gemini-helium",
		},
		input: 1048576, output: 65536, images: true,
		prices: map[string][2]float64{
			"google/gemini-4-hydrogen": {1.5, 7.5},
			"google/gemini-helium":     {1.5, 7.5},
		},
	},
	{
		provider: "google-gemini",
		// The Code Assist lineup (#2803): the shut-down gemini-2.5-flash and
		// deprecated gemini-3.5-flash are gone, Gemini CLI's "latest" rewrites
		// are listed, and every entry carries the real 1,048,576 / 65,536
		// limits.
		ids: []string{
			"google-gemini/gemini-2.5-flash-lite",
			"google-gemini/gemini-2.5-pro",
			"google-gemini/gemini-3-flash-preview",
			"google-gemini/gemini-3.1-flash-lite",
			"google-gemini/gemini-3.1-pro-preview",
			"google-gemini/gemini-3.5-flash-lite",
			"google-gemini/gemini-3.8-flash",
		},
		input: 1048576, output: 65536, images: true, subscription: true,
	},
	{
		provider: "anthropic",
		ids: []string{
			"anthropic/claude-fable-5-2",
			"anthropic/claude-fable-5-1",
			"anthropic/claude-fable-5",
			"anthropic/claude-opus-5-6",
			"anthropic/claude-opus-5-5",
			"anthropic/claude-opus-5",
			"anthropic/claude-opus-4-8",
			"anthropic/claude-opus-4-7",
			"anthropic/claude-opus-4-6",
			"anthropic/claude-opus-4-5",
			"anthropic/claude-sonnet-5-6",
			"anthropic/claude-sonnet-5-5",
			"anthropic/claude-sonnet-5",
			"anthropic/claude-sonnet-4-6",
			"anthropic/claude-haiku-5-5",
			"anthropic/claude-haiku-4-5",
		},
		absent: map[string]string{"anthropic/claude-sonnet-4-5": "claude-sonnet-4-5 was retired on 2026-11-30"},
		// Current models have a million-token context; the two older ones
		// below do not.
		input: 1000000, output: 128000, images: true,
		limits: map[string][2]int{
			"anthropic/claude-opus-4-5":  {200000, 64000},
			"anthropic/claude-haiku-4-5": {200000, 64000},
		},
		prices: map[string][2]float64{
			"anthropic/claude-opus-5-6":   {4, 20},
			"anthropic/claude-sonnet-5-6": {2, 10},
		},
	},
	{
		provider: "openai",
		// The OpenAI API models and the metadata the provider catalog check
		// found out of date: GPT-6.3 Astra, the end of the gpt-5.6-sol
		// promotional price, and gpt-5.4's 1.05M context (the row default).
		ids: []string{
			"openai/gpt-6.3-astra",
			"openai/gpt-6.2-astra",
			"openai/gpt-6.2-sol",
			"openai/gpt-6.1-terra",
			"openai/gpt-6.1-sol",
			"openai/gpt-6-astra",
			"openai/gpt-6-sol",
			"openai/gpt-6-luna",
			"openai/gpt-5.6",
			"openai/gpt-5.6-sol",
			"openai/gpt-5.6-terra",
			"openai/gpt-5.6-luna",
			"openai/gpt-5.5",
			"openai/gpt-5.4",
			"openai/gpt-5.4-mini",
			"openai/gpt-5.4-nano",
		},
		input: 1050000, output: 128000, images: true,
		limits: map[string][2]int{
			"openai/gpt-5.4-mini": {400000, 128000},
			"openai/gpt-5.4-nano": {400000, 128000},
		},
		prices: map[string][2]float64{
			"openai/gpt-6.3-astra": {8, 40},
			// gpt-5.6 is an alias that routes to gpt-5.6-sol, so it shares
			// its price.
			"openai/gpt-5.6":     {5, 30},
			"openai/gpt-5.6-sol": {5, 30},
		},
	},
	{
		provider: "openai-codex",
		ids: []string{
			"openai-codex/gpt-6.3-astra",
			"openai-codex/gpt-6.2-astra",
			"openai-codex/gpt-6.2-sol",
			"openai-codex/gpt-6.1-terra",
			"openai-codex/gpt-6.1-sol",
			"openai-codex/gpt-6-astra",
			"openai-codex/gpt-6-sol",
			"openai-codex/gpt-6-luna",
			"openai-codex/gpt-5.6-luna",
		},
		// Context windows are the default context_window Codex reports, not
		// its opt-in 872K maximum (#2801).
		input: 272000, output: 128000, images: true, subscription: true,
		limits: map[string][2]int{
			"openai-codex/gpt-6.2-sol":   {500000, 128000},
			"openai-codex/gpt-6.1-sol":   {500000, 128000},
			"openai-codex/gpt-6.1-terra": {500000, 128000},
		},
	},
	{
		provider: "github-copilot",
		// The models GitHub Copilot lists as generally available and not
		// retiring, so retired Copilot models do not linger in the catalog.
		ids: []string{
			"github-copilot/claude-fable-5.1",
			"github-copilot/claude-fable-5.2",
			"github-copilot/claude-haiku-5.5",
			"github-copilot/claude-opus-5.5",
			"github-copilot/claude-opus-5.6",
			"github-copilot/claude-sonnet-5",
			"github-copilot/claude-sonnet-5.5",
			"github-copilot/claude-sonnet-5.6",
			"github-copilot/gemini-4-carbon",
			"github-copilot/gemini-4-hydrogen",
			"github-copilot/gemini-4-neon",
			"github-copilot/gemini-helium",
			"github-copilot/gpt-5.3-codex",
			"github-copilot/gpt-5.4-nano",
			"github-copilot/gpt-5.6-luna",
			"github-copilot/gpt-5.6-sol",
			"github-copilot/gpt-6-astra",
			"github-copilot/gpt-6-luna",
			"github-copilot/gpt-6-sol",
			"github-copilot/gpt-6.1-sol",
			"github-copilot/gpt-6.1-terra",
			"github-copilot/gpt-6.2-astra",
			"github-copilot/gpt-6.2-sol",
			"github-copilot/gpt-6.3-astra",
			"github-copilot/grok-4.5",
			"github-copilot/grok-4.7",
			"github-copilot/kimi-k3.1-pro",
			"github-copilot/mai-code-2",
			"github-copilot/mai-code-2-flash",
		},
		input: 1050000, output: 128000, images: true, subscription: true,
		limits: map[string][2]int{
			"github-copilot/claude-fable-5.1":  {1000000, 128000},
			"github-copilot/claude-fable-5.2":  {1000000, 128000},
			"github-copilot/claude-haiku-5.5":  {1000000, 128000},
			"github-copilot/claude-opus-5.5":   {1000000, 128000},
			"github-copilot/claude-opus-5.6":   {1000000, 128000},
			"github-copilot/claude-sonnet-5":   {1000000, 128000},
			"github-copilot/claude-sonnet-5.5": {1000000, 128000},
			"github-copilot/claude-sonnet-5.6": {1000000, 128000},
			"github-copilot/gemini-4-carbon":   {1048576, 65536},
			"github-copilot/gemini-4-hydrogen": {1048576, 65536},
			"github-copilot/gemini-4-neon":     {1048576, 65536},
			"github-copilot/gemini-helium":     {1048576, 65536},
			"github-copilot/gpt-5.3-codex":     {400000, 128000},
			"github-copilot/gpt-5.4-nano":      {400000, 128000},
			"github-copilot/grok-4.5":          {500000, 128000},
			"github-copilot/grok-4.7":          {500000, 128000},
			"github-copilot/kimi-k3.1-pro":     {1048576, 1048576},
		},
	},
	{
		provider: "meta",
		// The Muse models Meta's Model API serves for text generation, each
		// with the 1,048,576-token context window its docs list, image input,
		// and a standard-rate price. The Spark-contributor IDs are gone: Meta
		// removes them on 2026-12-16.
		ids: []string{
			"meta/muse-spark-1.3",
			"meta/muse-spark-1.2",
			"meta/muse-spark-1.1",
			"meta/muse-wonder-1.0",
			"meta/muse-ember-1.1",
			"meta/muse-ember-1.0",
		},
		input: 1048576, output: 131072, images: true,
		limits: map[string][2]int{
			"meta/muse-ember-1.1": {1048576, 524288},
			"meta/muse-ember-1.0": {1048576, 524288},
		},
		prices: map[string][2]float64{
			"meta/muse-spark-1.3":  {1.25, 4.25},
			"meta/muse-wonder-1.0": {4, 20},
			"meta/muse-ember-1.1":  {0.07, 0.35},
			"meta/muse-ember-1.0":  {0.1, 0.5},
		},
	},
}

// TestCatalogLineups checks every provider's catalog entries against its
// catalogLineups row. Adding, removing, or repricing a model touches only
// that provider's row.
func TestCatalogLineups(t *testing.T) {
	var providers []string
	for _, lineup := range catalogLineups {
		providers = append(providers, lineup.provider)
		t.Run(lineup.provider, func(t *testing.T) { checkCatalogLineup(t, lineup) })
	}
	assert.ElementsMatch(t, Providers(), providers, "every provider needs a lineup row")
}

func checkCatalogLineup(t *testing.T, lineup catalogLineup) {
	t.Helper()
	assert.Equal(t, lineup.ids, FilterByProvider(lineup.provider))
	for id, reason := range lineup.absent {
		_, ok := Lookup(id)
		assert.False(t, ok, reason)
	}
	for _, entry := range EntriesByProvider(lineup.provider) {
		want := [2]int{lineup.input, lineup.output}
		if limits, ok := lineup.limits[entry.ID]; ok {
			want = limits
		}
		assert.Equal(t, want, [2]int{entry.InputTokens, entry.OutputTokens}, entry.ID)
		assert.Equal(t, lineup.images, entry.SupportsImageInput, entry.ID)
		if lineup.subscription {
			assert.Zero(t, entry.InputCostPerMTok, entry.ID)
			assert.Zero(t, entry.OutputCostPerMTok, entry.ID)
		} else {
			assert.Positive(t, entry.InputCostPerMTok, entry.ID)
			assert.Positive(t, entry.OutputCostPerMTok, entry.ID)
		}
	}
	for id := range lineup.limits {
		assert.Contains(t, lineup.ids, id, "limit override for an ID outside the lineup")
	}
	for id, want := range lineup.prices {
		entry, ok := Lookup(id)
		if assert.True(t, ok, id) {
			assert.Equal(t, want, [2]float64{entry.InputCostPerMTok, entry.OutputCostPerMTok}, id)
		}
	}
}

// TestCodexFallbackModelsAreInTheCodexLineup ties the codex CLI's built-in
// fallback list to the catalog's codex lineup, so neither can be carried
// forward without the other: issue #1199 was the catalog stuck a generation
// behind the CLI. The CLI names no default of its own since #1914; its
// config.toml does.
func TestCodexFallbackModelsAreInTheCodexLineup(t *testing.T) {
	definition, ok := clidefs.MustBuiltin().Lookup("codex")
	if assert.True(t, ok) {
		assert.Empty(t, definition.ModelOrDefault(""))
		assert.NotEmpty(t, definition.Doctor.KnownModels)
		for _, model := range definition.Doctor.KnownModels {
			assert.Contains(t, FilterByProvider("openai-codex"), "openai-codex/"+model)
		}
	}
}

// TestCatalogPricesAreSetTogether checks that input and output prices are
// only ever set as a pair, so cost estimates never price one side of a run at
// zero. Which providers are priced per token and which are billed by
// subscription is pinned per row in catalogLineups.
func TestCatalogPricesAreSetTogether(t *testing.T) {
	priced := 0
	for _, entry := range Entries() {
		in, out := entry.InputCostPerMTok, entry.OutputCostPerMTok
		if in == 0 && out == 0 {
			continue
		}
		priced++
		assert.Positive(t, in, entry.ID)
		assert.Positive(t, out, entry.ID)
	}
	assert.NotZero(t, priced)

	opus, _ := Lookup("anthropic/claude-opus-5-5")
	assert.Equal(t, 4.0, opus.InputCostPerMTok)
	assert.Equal(t, 20.0, opus.OutputCostPerMTok)
}

func TestMustParseCatalog(t *testing.T) {
	assert.Equal(t, []Entry{{ID: "acme/rocket-1", InputTokens: 1000, OutputTokens: 100}}, mustParseCatalog([]byte(testCatalog)))
	assert.PanicsWithError(t, "loading model catalog: model catalog is empty", func() { mustParseCatalog([]byte(`[]`)) })
}

func TestProviderOf(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"openai/gpt-5.5", "openai"},
		{"  anthropic/claude  ", "anthropic"},
		{"", ""},
		{"   ", ""},
		{"no-slash", ""},
		{"/leading-slash", ""},
	} {
		assert.Equal(t, tc.want, ProviderOf(tc.in), "ProviderOf(%q)", tc.in)
	}
}

func TestHasProvider(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want bool
	}{
		{"openai", true},
		{"  anthropic\t", true},
		{"does-not-exist", false},
		{"", false},
		{"   ", false},
	} {
		assert.Equal(t, tc.want, HasProvider(tc.in), "HasProvider(%q)", tc.in)
	}
}

func TestProviderFiltersTreatBlankAsAll(t *testing.T) {
	for _, blank := range []string{"", "  \t"} {
		assert.Equal(t, List(), FilterByProvider(blank))
		assert.Equal(t, Entries(), EntriesByProvider(blank))
	}
	assert.Equal(t, FilterByProvider("openai"), FilterByProvider("  openai  "))
}

func TestEntriesByProvider(t *testing.T) {
	useEmbeddedAfter(t)
	UseCatalog([]Entry{{ID: "acme/a"}, {ID: "other/b"}, {ID: "acme/c"}})
	assert.Equal(t, []Entry{{ID: "acme/a"}, {ID: "acme/c"}}, EntriesByProvider(" acme "))
	assert.Empty(t, EntriesByProvider("does-not-exist"))
}

func TestProvidersSkipsEntriesWithoutProvider(t *testing.T) {
	useEmbeddedAfter(t)
	// UseCatalog does not validate, so IDs without a provider prefix can be served.
	UseCatalog([]Entry{{ID: "bare-model"}, {ID: "acme/a"}, {ID: "/no-provider"}, {ID: "acme/b"}, {ID: "other/c"}})
	assert.Equal(t, []string{"acme", "other"}, Providers())
	assert.False(t, HasProvider(""))
}
