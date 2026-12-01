package cmd

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/models"
	"github.com/lsegal/aviary/internal/testenv"
)

// catalogURL is where the model catalog is downloaded from. Go tests start
// with it empty so they never reach the network; tests that download set it.
var catalogURL = defaultCatalogURL()

// isGoTestProcess reports whether the binary is a Go test; tests replace it to
// cover the release-binary default.
var isGoTestProcess = testenv.IsGoTestProcess

func defaultCatalogURL() string {
	if isGoTestProcess() {
		return ""
	}
	return models.CatalogURL
}

// catalogStartupTimeout bounds the catalog download aviary serve starts.
const catalogStartupTimeout = 15 * time.Second

// catalogCachePath returns where the downloaded model catalog is cached: the
// cache dir beside the --config file, or under the config base dir.
func catalogCachePath() string {
	dir := config.BaseDir()
	if strings.TrimSpace(cfgFile) != "" {
		if resolved, err := resolveConfigPath(cfgFile); err == nil {
			dir = filepath.Dir(resolved)
		}
	}
	return models.CachePath(dir)
}

// loadCachedCatalog serves the cached model catalog when it is valid, and
// otherwise keeps the embedded one.
func loadCachedCatalog() {
	if err := models.LoadCachedCatalog(catalogCachePath()); err != nil {
		slog.Debug("using embedded model catalog", "reason", err)
	}
}

// refreshCatalogInBackground downloads the latest model catalog without
// blocking the caller; a failure keeps the catalog already being served.
func refreshCatalogInBackground(ctx context.Context) {
	if catalogURL == "" {
		return
	}
	path := catalogCachePath()
	go func() {
		ctx, cancel := context.WithTimeout(ctx, catalogStartupTimeout)
		defer cancel()
		result, err := models.UpdateCatalog(ctx, nil, catalogURL, path)
		if err != nil {
			slog.Warn("model catalog update failed; using the catalog already available", "err", err)
			return
		}
		if result == models.Updated {
			slog.Info("model catalog updated", "path", path)
		}
	}()
}
