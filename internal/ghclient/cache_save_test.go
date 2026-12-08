package ghclient

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/chadmayfield/gh-repos-hud/internal/model"
)

func stateNamed(name string) *model.State {
	return &model.State{FetchedAt: time.Now(), Owners: []model.Owner{{Name: name, Repos: []model.Repo{}}}}
}

func freshCache(t *testing.T) string {
	t.Helper()
	p := testCachePath(t)
	_ = os.RemoveAll(filepath.Dir(p))
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(p)) })
	return p
}

func TestSaveCacheFailureKeepsPreviousCache(t *testing.T) {
	freshCache(t)
	if err := saveCache(stateNamed("first")); err != nil {
		t.Fatalf("first save: %v", err)
	}

	orig := encodeCache
	errEncode := errors.New("disk full")
	encodeCache = func(w io.Writer, _ cacheEnvelope) error {
		_, _ = w.Write([]byte("partial"))
		return errEncode
	}
	t.Cleanup(func() { encodeCache = orig })

	if err := saveCache(stateNamed("second")); !errors.Is(err, errEncode) {
		t.Fatalf("failed save returned %v, want the encode error", err)
	}
	got, ok := loadCache(time.Minute)
	if !ok || len(got.Owners) != 1 || got.Owners[0].Name != "first" {
		t.Fatalf("after a failed save, loadCache = %+v, %v; want the first snapshot", got, ok)
	}
}

func TestSaveCacheLeavesNoTempFiles(t *testing.T) {
	p := freshCache(t)
	if err := saveCache(stateNamed("a")); err != nil {
		t.Fatal(err)
	}
	orig := encodeCache
	encodeCache = func(io.Writer, cacheEnvelope) error { return errors.New("boom") }
	t.Cleanup(func() { encodeCache = orig })
	_ = saveCache(stateNamed("b"))

	entries, err := os.ReadDir(filepath.Dir(p))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(p) {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("cache dir holds %q, want only %q", names, filepath.Base(p))
	}
}

func TestSaveCacheReplacesAndKeepsPermissions(t *testing.T) {
	p := freshCache(t)
	for _, name := range []string{"first", "second"} {
		if err := saveCache(stateNamed(name)); err != nil {
			t.Fatalf("save %s: %v", name, err)
		}
	}
	got, ok := loadCache(time.Minute)
	if !ok || got.Owners[0].Name != "second" {
		t.Fatalf("loadCache = %+v, %v; want the second snapshot", got, ok)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	// Windows has no POSIX mode bits; os.Stat reports 0666 there.
	if perm := info.Mode().Perm(); runtime.GOOS != "windows" && perm != 0o600 {
		t.Errorf("cache file mode = %o, want 600", perm)
	}
}
