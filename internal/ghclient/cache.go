package ghclient

import (
	"encoding/gob"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/chadmayfield/gh-repos-hud/internal/model"
)

// Cache is a single-file, TTL-bounded snapshot of the last fetch. It lets
// repeated runs (and --watch ticks) reuse data instead of re-querying the
// GraphQL API, which is point-metered and easily exhausted. gob is used (not
// JSON) so the computed CI/Health enums — which are json:"-" for the public
// --json output — still round-trip.

func cachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gh-repos-hud", "state.gob"), nil
}

// cacheVersion is bumped whenever the cached model shape changes, so a binary
// never decodes an incompatible older cache (which could yield partial data).
const cacheVersion = 4

type cacheEnvelope struct {
	Version int
	State   model.State
}

// loadCache returns the cached state if it exists, is younger than ttl, and was
// written by a matching cache version.
func loadCache(ttl time.Duration) (*model.State, bool) {
	p, err := cachePath()
	if err != nil {
		return nil, false
	}
	info, err := os.Stat(p)
	if err != nil || time.Since(info.ModTime()) > ttl {
		return nil, false
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }() // read-only; a close error loses nothing
	var env cacheEnvelope
	if err := gob.NewDecoder(f).Decode(&env); err != nil || env.Version != cacheVersion {
		return nil, false
	}
	// gob does not send empty slices, so an owner saved with no repos comes
	// back nil. Restore [] so --json output matches a fresh fetch.
	for i := range env.State.Owners {
		if env.State.Owners[i].Repos == nil {
			env.State.Owners[i].Repos = []model.Repo{}
		}
	}
	env.State.FromCache = true
	return &env.State, true
}

// encodeCache is replaced in tests to simulate a failed write.
var encodeCache = func(w io.Writer, env cacheEnvelope) error {
	return gob.NewEncoder(w).Encode(env)
}

// saveCache writes the snapshot. Callers treat it as best effort and ignore
// the error; tests check it.
func saveCache(st *model.State) error {
	p, err := cachePath()
	if err != nil {
		return err
	}
	// 0700 dir / 0600 file: the snapshot contains private repo names and alert
	// counts, so keep it readable only by the owner (not world-readable).
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	// Write a temp file in the same directory, then rename it over the cache.
	// The rename is atomic on one filesystem, so a reader sees the old or the
	// new snapshot, never a partial one, and a failed write keeps the old one.
	// os.CreateTemp creates the file with mode 0600.
	f, err := os.CreateTemp(filepath.Dir(p), "state-*.gob.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	err = encodeCache(f, cacheEnvelope{Version: cacheVersion, State: *st})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, p)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}
