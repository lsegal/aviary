package models

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// CatalogURL is where the docs site publishes the latest model catalog.
const CatalogURL = "https://aviary.bot/providers/catalog.json"

// maxCatalogBytes bounds a downloaded catalog.
const maxCatalogBytes = 8 << 20

// CachePath returns where a downloaded catalog is cached under the Aviary
// config dir.
func CachePath(configDir string) string {
	return filepath.Join(configDir, "cache", "catalog.json")
}

// UpdateResult reports what UpdateCatalog did.
type UpdateResult int

const (
	// Updated means the downloaded catalog was written to the cache.
	Updated UpdateResult = iota + 1
	// AlreadyCurrent means the cache already held the downloaded catalog.
	AlreadyCurrent
)

// UpdateCatalog downloads the catalog at url and, when it is valid, writes it
// to cachePath and serves it. On any error the cache and the catalog being
// served are left unchanged. A nil client uses a client with a 10s timeout.
func UpdateCatalog(ctx context.Context, client *http.Client, url, cachePath string) (UpdateResult, error) {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	data, err := downloadCatalog(ctx, client, url)
	if err != nil {
		return 0, err
	}
	entries, err := ParseCatalog(data)
	if err != nil {
		return 0, fmt.Errorf("downloaded catalog is invalid: %w", err)
	}
	existing, err := os.ReadFile(cachePath)
	if err == nil && bytes.Equal(existing, data) {
		UseCatalog(entries)
		return AlreadyCurrent, nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, fmt.Errorf("reading cached catalog: %w", err)
	}
	if err := writeFileAtomic(cachePath, data); err != nil {
		return 0, fmt.Errorf("caching catalog: %w", err)
	}
	UseCatalog(entries)
	return Updated, nil
}

func downloadCatalog(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("downloading catalog: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading catalog: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading catalog: %s returned %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCatalogBytes+1))
	if err != nil {
		return nil, fmt.Errorf("downloading catalog: %w", err)
	}
	if len(data) > maxCatalogBytes {
		return nil, fmt.Errorf("downloading catalog: larger than %d bytes", maxCatalogBytes)
	}
	return data, nil
}

// tempFile is the part of *os.File that writeFileAtomic uses.
type tempFile interface {
	io.Writer
	Close() error
	Name() string
}

// createTempFile creates writeFileAtomic's temporary file. Tests replace it
// to simulate write and close failures.
var createTempFile = func(dir, pattern string) (tempFile, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// writeFileAtomic writes data to path through a temporary file in the same
// directory, so a failed write never leaves a partial catalog behind.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := createTempFile(dir, ".catalog-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) //nolint:errcheck
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
