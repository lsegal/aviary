package cmd

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

func TestSweepStaleWatchDirsMissingParent(t *testing.T) {
	if removed := sweepStaleWatchDirs(filepath.Join(t.TempDir(), "missing")); removed != nil {
		t.Errorf("sweeping a missing parent removed %v", removed)
	}
}

func TestFreeWatchPortDefaultsStart(t *testing.T) {
	port, err := freeWatchPort(0)
	if err != nil {
		t.Fatal(err)
	}
	if port < defaultWatchPort || port >= defaultWatchPort+100 {
		t.Errorf("freeWatchPort(0) = %d, want a port from %d", port, defaultWatchPort)
	}
}

func TestFreeWatchPortNoPortInRange(t *testing.T) {
	port, err := freeWatchPort(65536)
	if err == nil || port != 0 {
		t.Fatalf("freeWatchPort(65536) = %d, %v; want an error", port, err)
	}
	if want := "no free port found in 65536-65635"; err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
}

func TestWatchPortFreeRejectsUnbindablePort(t *testing.T) {
	if watchPortFree(-1) {
		t.Error("port -1 reported free")
	}
}

func TestEndWatchSessionWithoutDirRestoresEnv(t *testing.T) {
	t.Setenv("AVIARY_WATCH_TEST_SET", "before")
	t.Setenv("AVIARY_WATCH_TEST_UNSET", "")
	_ = os.Unsetenv("AVIARY_WATCH_TEST_UNSET")
	s := &watchSession{}
	for _, key := range []string{"AVIARY_WATCH_TEST_SET", "AVIARY_WATCH_TEST_UNSET"} {
		if err := s.setEnv(key, "during"); err != nil {
			t.Fatal(err)
		}
	}
	// A second set keeps the first value it replaced.
	if err := s.setEnv("AVIARY_WATCH_TEST_SET", "again"); err != nil {
		t.Fatal(err)
	}
	var warn bytes.Buffer
	endWatchSession(s, &warn)
	if warn.Len() != 0 {
		t.Errorf("ending the session warned: %s", warn.String())
	}
	if got := os.Getenv("AVIARY_WATCH_TEST_SET"); got != "before" {
		t.Errorf("AVIARY_WATCH_TEST_SET = %q, want restored to before", got)
	}
	if _, ok := os.LookupEnv("AVIARY_WATCH_TEST_UNSET"); ok {
		t.Error("AVIARY_WATCH_TEST_UNSET is still set")
	}
}

// startTestWatchSession starts a session under parent from a bare config,
// saving the environment the session sets so the test restores it.
func startTestWatchSession(t *testing.T, parent string, global *config.Config, choice watchAgentChoice) (*watchSession, error) {
	t.Helper()
	t.Setenv("AVIARY_CONFIG_BASE_DIR", "")
	t.Setenv("AVIARY_PID_FILE", "")
	t.Cleanup(restoreWatchLookups)
	return startWatchSession(parent, watchSessionParams{
		global:  global,
		sources: globalWatchSources{authDir: filepath.Join(t.TempDir(), "auth")},
		choice:  choice,
		targets: []string{"aviary-test/repo"},
	})
}

func TestStartWatchSessionModelBalance(t *testing.T) {
	s, err := startTestWatchSession(t, t.TempDir(), &config.Config{}, watchAgentChoice{
		Model:        config.Models("claude/opus", "codex/gpt-5"),
		ModelBalance: config.ModelBalanceRandom,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { endWatchSession(s, io.Discard) })
	cfg, err := config.Load(s.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Projects.ModelBalance != config.ModelBalanceRandom {
		t.Errorf("projects.model_balance = %q, want the flag's %q", cfg.Projects.ModelBalance, config.ModelBalanceRandom)
	}
	if got := cfg.Projects.Model.String(); !strings.Contains(got, "claude/opus") || !strings.Contains(got, "codex/gpt-5") {
		t.Errorf("projects.model = %q, want both flag models", got)
	}
}

func TestStartWatchSessionFailsBeforeCreatingDir(t *testing.T) {
	for name, tc := range map[string]struct {
		parent func(t *testing.T) string
		global *config.Config
		want   string
	}{
		"no free port": {
			parent: func(t *testing.T) string { return t.TempDir() },
			global: &config.Config{Server: config.ServerConfig{Port: 65536}},
			want:   "no free port found",
		},
		"missing parent": {
			parent: func(t *testing.T) string { return filepath.Join(t.TempDir(), "missing") },
			global: &config.Config{},
			want:   "creating the watch session directory",
		},
	} {
		t.Run(name, func(t *testing.T) {
			parent := tc.parent(t)
			s, err := startTestWatchSession(t, parent, tc.global, watchAgentChoice{})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want one containing %q", err, tc.want)
			}
			if s != nil {
				t.Errorf("a failed start returned session %+v", s)
			}
			if entries, _ := os.ReadDir(parent); len(entries) != 0 {
				t.Errorf("a failed start left %d entries in the parent", len(entries))
			}
			if got := os.Getenv("AVIARY_CONFIG_BASE_DIR"); got != "" {
				t.Errorf("AVIARY_CONFIG_BASE_DIR = %q after a failed start", got)
			}
		})
	}
}

// A setup step failing after the directory exists returns the session, so
// ending it removes the directory and restores the environment.
func TestStartWatchSessionSetupFailures(t *testing.T) {
	boom := errors.New("boom")
	failEnv := func(failKey string) func() {
		return func() {
			setWatchEnv = func(key, value string) error {
				if key == failKey {
					return boom
				}
				return os.Setenv(key, value)
			}
		}
	}
	for name, tc := range map[string]struct {
		inject func()
		want   string
	}{
		"config base dir": {failEnv("AVIARY_CONFIG_BASE_DIR"), "setting the config base directory: boom"},
		"pid file":        {failEnv("AVIARY_PID_FILE"), "setting the PID file: boom"},
		"data dirs": {func() {
			ensureWatchDirs = func() error { return boom }
		}, "initializing the watch session directory: boom"},
		"config": {func() {
			saveWatchConfig = func(string, *config.Config) error { return boom }
		}, "writing the watch session config: boom"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Cleanup(func() {
				setWatchEnv = os.Setenv
				ensureWatchDirs = store.EnsureDirs
				saveWatchConfig = config.Save
			})
			tc.inject()
			s, err := startTestWatchSession(t, t.TempDir(), &config.Config{}, watchAgentChoice{})
			if !errors.Is(err, boom) || err.Error() != tc.want {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if s == nil || s.Dir == "" {
				t.Fatalf("a failed setup returned no session to end: %+v", s)
			}
			if _, err := os.Stat(s.Dir); err != nil {
				t.Fatalf("session dir missing before ending: %v", err)
			}
			var warn bytes.Buffer
			endWatchSession(s, &warn)
			if warn.Len() != 0 {
				t.Errorf("ending the session warned: %s", warn.String())
			}
			if _, err := os.Stat(s.Dir); !os.IsNotExist(err) {
				t.Errorf("session dir still there: %v", err)
			}
			if got := os.Getenv("AVIARY_CONFIG_BASE_DIR"); got != "" {
				t.Errorf("AVIARY_CONFIG_BASE_DIR = %q after ending, want restored", got)
			}
			if got := config.DefaultPath(); got == s.ConfigPath {
				t.Error("the default config path still points at the session")
			}
		})
	}
}

func TestResolveGlobalWatchSourcesBadConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	if err := os.WriteFile(path, []byte("agents: [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, cfg, err := resolveGlobalWatchSources(path); err == nil || cfg != nil || !strings.HasPrefix(err.Error(), "reading your Aviary config: ") {
		t.Errorf("resolveGlobalWatchSources(bad yaml) = %v, %v; want a config read error", cfg, err)
	}
}

func TestStartWatchSessionRejectsBadModelBalance(t *testing.T) {
	parent := t.TempDir()
	s, err := startTestWatchSession(t, parent, &config.Config{}, watchAgentChoice{ModelBalance: "bogus"})
	if err == nil || s != nil || !strings.Contains(err.Error(), "projects.") {
		t.Fatalf("start with --model-balance bogus = %+v, %v; want a projects. error", s, err)
	}
	if entries, _ := os.ReadDir(parent); len(entries) != 0 {
		t.Errorf("a rejected start left %d entries in the parent", len(entries))
	}
}
