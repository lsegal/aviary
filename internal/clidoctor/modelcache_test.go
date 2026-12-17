package clidoctor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/clidefs"
)

// codexFixture is a `codex debug models` answer with hidden rows and its
// listed rows out of priority order.
func codexFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "codex_debug_models.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// fakeCodex answers the built-in codex definition's probes and counts how
// many times its model catalog was asked for.
type fakeCodex struct {
	mu       sync.Mutex
	version  string
	auth     string
	catalog  []byte
	listed   bool
	catalogs int
}

func newFakeCodex(t *testing.T) *fakeCodex {
	return &fakeCodex{version: "codex-cli 0.153.2", auth: "Logged in using ChatGPT", catalog: codexFixture(t), listed: true}
}

func (f *fakeCodex) set(update func(*fakeCodex)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	update(f)
}

func (f *fakeCodex) catalogCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.catalogs
}

func (f *fakeCodex) doctor(cache *ModelCache) *Doctor {
	return &Doctor{
		Registry: clidefs.MustBuiltin(),
		LookPath: func(binary string) (string, error) { return "/opt/" + binary, nil },
		Version: func(context.Context, string) ([]byte, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return []byte(f.version + "\n"), nil
		},
		Run: func(_ context.Context, argv []string, _ clidefs.Doctor, _ []string) ([]byte, bool) {
			f.mu.Lock()
			defer f.mu.Unlock()
			switch strings.Join(argv[1:], " ") {
			case "login status":
				return []byte(f.auth + "\n"), true
			case "debug models":
				f.catalogs++
				return f.catalog, f.listed
			}
			return nil, false
		},
		ModelCache: cache,
	}
}

// codexHome points the codex definition's config home at a fresh directory,
// writing config.toml when it is given.
func codexHome(t *testing.T, configTOML string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	if configTOML != "" {
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(configTOML), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// TestCodexReportsItsAccountCatalog checks the codex report is exactly the
// listed models the CLI returns, hidden rows dropped, in the CLI's priority
// order, with its highest-priority model as the default when its config names
// none.
func TestCodexReportsItsAccountCatalog(t *testing.T) {
	codexHome(t, "")
	report := newFakeCodex(t).doctor(nil).Probe(context.Background(), "codex")
	want := "codex/gpt-6-astra,codex/gpt-5.6-sol,codex/gpt-5.6-terra,codex/gpt-5.6-luna"
	if got := strings.Join(report.Models, ","); got != want {
		t.Errorf("models = %q, want %q", got, want)
	}
	if report.DefaultModel != "gpt-6-astra" {
		t.Errorf("default = %q, want the highest-priority listed model", report.DefaultModel)
	}
	if report.ModelNote != "" {
		t.Errorf("note = %q, want none for a list the CLI gave", report.ModelNote)
	}
}

// TestCodexDefaultIsItsConfiguredModel checks the reported default is the
// model codex's config.toml names, first in the list, and that a profile's
// model further down the file is not mistaken for it.
func TestCodexDefaultIsItsConfiguredModel(t *testing.T) {
	codexHome(t, "model = \"gpt-5.6-terra\"\n\n[profiles.local]\nmodel = \"gemma\"\n")
	report := newFakeCodex(t).doctor(nil).Probe(context.Background(), "codex")
	if report.DefaultModel != "gpt-5.6-terra" {
		t.Errorf("default = %q, want the config.toml model", report.DefaultModel)
	}
	want := "codex/gpt-5.6-terra,codex/gpt-6-astra,codex/gpt-5.6-sol,codex/gpt-5.6-luna"
	if got := strings.Join(report.Models, ","); got != want {
		t.Errorf("models = %q, want the default first: %q", got, want)
	}
}

// TestCodexConfiguredModelLeadsEvenWhenUnlisted checks a configured model the
// catalog does not list is still reported as the default, ahead of the list,
// since it is what codex runs.
func TestCodexConfiguredModelLeadsEvenWhenUnlisted(t *testing.T) {
	codexHome(t, "model = \"gpt-6.2-sol\"\n")
	report := newFakeCodex(t).doctor(nil).Probe(context.Background(), "codex")
	if report.DefaultModel != "gpt-6.2-sol" || report.Models[0] != "codex/gpt-6.2-sol" || len(report.Models) != 5 {
		t.Errorf("default = %q, models = %v; want the configured model first, then the four listed", report.DefaultModel, report.Models)
	}
}

// TestCodexFallsBackToBuiltinList checks a failed listing reports the built-in
// lineup with the fallback note, and no default unless codex's config names
// one: nothing says codex would pick the list's first entry.
func TestCodexFallsBackToBuiltinList(t *testing.T) {
	codexHome(t, "")
	fake := newFakeCodex(t)
	fake.listed = false
	report := fake.doctor(nil).Probe(context.Background(), "codex")
	if report.ModelNote != "could not list from codex; showing built-in list" {
		t.Errorf("note = %q", report.ModelNote)
	}
	if len(report.Models) == 0 || report.Models[0] != "codex/gpt-6.3-astra" {
		t.Errorf("models = %v, want the built-in lineup", report.Models)
	}
	if report.DefaultModel != "" {
		t.Errorf("default = %q, want none from a fallback list", report.DefaultModel)
	}

	codexHome(t, "model = \"gpt-5.6-sol\"\n")
	report = fake.doctor(nil).Probe(context.Background(), "codex")
	if report.DefaultModel != "gpt-5.6-sol" || report.Models[0] != "codex/gpt-5.6-sol" {
		t.Errorf("default = %q, models = %v; want the configured model first", report.DefaultModel, report.Models)
	}

	// Unparsable output is a failure too, however the command exited.
	fake.set(func(f *fakeCodex) { f.listed, f.catalog = true, []byte("not json") })
	if got := fake.doctor(nil).Probe(context.Background(), "codex").ModelNote; got != FallbackModelsNote("codex") {
		t.Errorf("unparsable note = %q", got)
	}
}

// TestModelCacheServesFreshEntries checks a cached list is served without
// asking the CLI again while it is fresh.
func TestModelCacheServesFreshEntries(t *testing.T) {
	codexHome(t, "")
	fake := newFakeCodex(t)
	cache := NewModelCache(time.Hour)
	doctor := fake.doctor(cache)
	first := doctor.Probe(context.Background(), "codex")
	fake.set(func(f *fakeCodex) {
		f.catalog = []byte(`{"models":[{"slug":"gpt-7","visibility":"list","priority":1}]}`)
	})
	second := doctor.Probe(context.Background(), "codex")
	if fake.catalogCalls() != 1 {
		t.Errorf("catalog asked %d times, want once", fake.catalogCalls())
	}
	if strings.Join(second.Models, ",") != strings.Join(first.Models, ",") {
		t.Errorf("second report = %v, want the cached %v", second.Models, first.Models)
	}
}

// TestModelCacheRefreshesStaleEntriesInBackground checks an entry past its
// TTL is still served at once and replaced by a background probe.
func TestModelCacheRefreshesStaleEntriesInBackground(t *testing.T) {
	codexHome(t, "")
	fake := newFakeCodex(t)
	cache := NewModelCache(time.Hour)
	now := time.Now()
	cache.now = func() time.Time { return now }
	doctor := fake.doctor(cache)
	doctor.Probe(context.Background(), "codex")

	fake.set(func(f *fakeCodex) {
		f.catalog = []byte(`{"models":[{"slug":"gpt-7","visibility":"list","priority":1}]}`)
	})
	now = now.Add(2 * time.Hour)
	stale := doctor.Probe(context.Background(), "codex")
	if stale.Models[0] != "codex/gpt-6-astra" {
		t.Errorf("stale report = %v, want the cached list served without waiting", stale.Models)
	}
	cache.background.Wait()
	if fake.catalogCalls() != 2 {
		t.Errorf("catalog asked %d times, want a background refresh", fake.catalogCalls())
	}
	if got := doctor.Probe(context.Background(), "codex").Models; strings.Join(got, ",") != "codex/gpt-7" {
		t.Errorf("after refresh = %v, want the new catalog", got)
	}
}

// TestModelCacheInvalidation checks a new CLI version, a sign-in change, and
// an explicit Invalidate each ask the CLI again, and that a failed listing is
// not cached.
func TestModelCacheInvalidation(t *testing.T) {
	codexHome(t, "")
	fake := newFakeCodex(t)
	cache := NewModelCache(time.Hour)
	doctor := fake.doctor(cache)
	probe := func() Report { return doctor.Probe(context.Background(), "codex") }

	probe()
	fake.set(func(f *fakeCodex) { f.version = "codex-cli 0.154.0" })
	probe()
	if fake.catalogCalls() != 2 {
		t.Fatalf("catalog asked %d times after a version change, want 2", fake.catalogCalls())
	}
	fake.set(func(f *fakeCodex) { f.auth = "Logged in using an API key" })
	probe()
	if fake.catalogCalls() != 3 {
		t.Fatalf("catalog asked %d times after a sign-in change, want 3", fake.catalogCalls())
	}
	cache.Invalidate()
	probe()
	if fake.catalogCalls() != 4 {
		t.Fatalf("catalog asked %d times after Invalidate, want 4", fake.catalogCalls())
	}

	fake.set(func(f *fakeCodex) { f.listed = false; f.version = "codex-cli 0.155.0" })
	if got := probe().ModelNote; got != FallbackModelsNote("codex") {
		t.Fatalf("note = %q, want the fallback", got)
	}
	fake.set(func(f *fakeCodex) { f.listed = true })
	if got := probe().ModelNote; got != "" {
		t.Errorf("note = %q after the CLI answered again; a fallback must not be cached", got)
	}
	if fake.catalogCalls() != 6 {
		t.Errorf("catalog asked %d times, want 6", fake.catalogCalls())
	}
}

func TestNewModelCacheDefaultsNonPositiveTTL(t *testing.T) {
	for _, ttl := range []time.Duration{0, -time.Minute} {
		if got := NewModelCache(ttl).ttl; got != DefaultModelCacheTTL {
			t.Errorf("NewModelCache(%v).ttl = %v, want %v", ttl, got, DefaultModelCacheTTL)
		}
	}
	if got := NewModelCache(time.Minute).ttl; got != time.Minute {
		t.Errorf("NewModelCache(1m).ttl = %v, want 1m", got)
	}
}

func TestModelCacheInvalidateNamedKeepsOthers(t *testing.T) {
	cache := NewModelCache(time.Hour)
	listing := modelListing{Discovered: true}
	cache.store("codex", "k", listing)
	cache.store("claude", "k", listing)
	cache.store("gemini", "k", listing)

	cache.Invalidate("codex", "gemini")

	for name, want := range map[string]cacheState{"codex": cacheMiss, "gemini": cacheMiss, "claude": cacheFresh} {
		if _, got := cache.lookup(name, "k"); got != want {
			t.Errorf("lookup(%q) state = %v, want %v", name, got, want)
		}
	}
}

func TestModelCacheRefreshRunsOncePerCLI(t *testing.T) {
	cache := NewModelCache(time.Hour)
	started := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	probes := 0
	probe := func() modelListing {
		mu.Lock()
		probes++
		mu.Unlock()
		close(started)
		<-release
		return modelListing{Discovered: true}
	}

	cache.refreshInBackground("codex", "k", probe)
	<-started
	// A second refresh while the first is in flight is dropped.
	cache.refreshInBackground("codex", "k", func() modelListing {
		t.Error("second refresh ran while the first was in flight")
		return modelListing{}
	})
	close(release)
	cache.background.Wait()

	if probes != 1 {
		t.Fatalf("probes = %d, want 1", probes)
	}
	if _, state := cache.lookup("codex", "k"); state != cacheFresh {
		t.Fatalf("state after refresh = %v, want fresh", state)
	}
	cache.mu.Lock()
	inFlight := cache.refreshing["codex"]
	cache.mu.Unlock()
	if inFlight {
		t.Fatal("refresh still marked in flight after it finished")
	}

	// Once finished, the next refresh runs again.
	ran := make(chan struct{})
	cache.refreshInBackground("codex", "k", func() modelListing {
		close(ran)
		return modelListing{Discovered: true}
	})
	cache.background.Wait()
	select {
	case <-ran:
	default:
		t.Fatal("refresh after the first finished did not run")
	}
}
