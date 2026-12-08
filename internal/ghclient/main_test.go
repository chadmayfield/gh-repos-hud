package ghclient

import (
	"fmt"
	"os"
	"testing"
)

// testCacheRoot is the temp folder TestMain points the user cache at.
var testCacheRoot string

// TestMain points the user cache directory at a temp folder, so tests that
// save or remove the cache never touch the developer's real cache.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ghclient-test-cache")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	testCacheRoot = dir
	_ = os.Setenv("HOME", dir)           // macOS: ~/Library/Caches
	_ = os.Setenv("XDG_CACHE_HOME", dir) // Linux
	_ = os.Setenv("LocalAppData", dir)   // Windows
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
