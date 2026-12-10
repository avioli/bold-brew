package services

import (
	"os"
	"path/filepath"
	"time"

	"github.com/adrg/xdg"
)

// cacheShortTTL is how long installed package data is reused.
const cacheShortTTL = 1 * time.Hour

// getCacheDir returns the cache directory following XDG Base Directory Specification.
func getCacheDir() string {
	return filepath.Join(xdg.CacheHome, "bbrew")
}

// ensureCacheDir creates the cache directory if it doesn't exist.
func ensureCacheDir() error {
	cacheDir := getCacheDir()
	if _, err := os.Stat(cacheDir); os.IsNotExist(err) {
		return os.MkdirAll(cacheDir, 0750)
	}
	return nil
}

// readCacheFile reads a cached file of any age if it exists and meets the
// minimum size. Returns nil if the cache cannot be used.
//
// The startup data (installed packages, formula and cask lists, analytics)
// is read this way: the TUI shows it at once, and the refresh that follows
// startup (after `brew update`, or straight away) fetches everything again.
func readCacheFile(filename string, minSize int64) []byte {
	return readCacheFileWithTTL(filename, minSize, time.Duration(1<<63-1))
}

// readCacheFileWithTTL reads a cached file with a custom TTL.
func readCacheFileWithTTL(filename string, minSize int64, ttl time.Duration) []byte {
	cacheFile := filepath.Join(getCacheDir(), filename)
	fileInfo, err := os.Stat(cacheFile)
	if err != nil || fileInfo.Size() < minSize {
		return nil
	}
	if time.Since(fileInfo.ModTime()) > ttl {
		return nil
	}
	// #nosec G304 -- cacheFile path is safely constructed from getCacheDir
	data, err := os.ReadFile(cacheFile)
	if err != nil || len(data) == 0 {
		return nil
	}
	return data
}

// writeCacheFile saves data to a cache file.
func writeCacheFile(filename string, data []byte) {
	cacheFile := filepath.Join(getCacheDir(), filename)
	_ = os.WriteFile(cacheFile, data, 0600)
}
