package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lsegal/aviary/internal/store"
)

func TestMain(m *testing.M) {
	// The CLI end-to-end tests re-run this binary as the aviary CLI and
	// server; see runCLIProcess.
	if os.Getenv(cliProcessEnv) == "1" {
		useModelServer()
		Execute()
		os.Exit(0)
	}

	base, err := os.MkdirTemp("", "aviary-cmd-test-*")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(base) }()

	configHome := filepath.Join(base, "config")
	dataDir := filepath.Join(configHome, "aviary")

	if err := os.Setenv("XDG_CONFIG_HOME", configHome); err != nil {
		panic(err)
	}
	if err := os.Setenv("AVIARY_CONFIG_BASE_DIR", dataDir); err != nil {
		panic(err)
	}
	store.SetDataDir(dataDir)

	code := m.Run()
	store.SetDataDir("")
	os.Exit(code)
}
