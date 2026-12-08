package ghclient

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chadmayfield/gh-repos-hud/internal/model"
)

func serverError(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusInternalServerError)
}

func fetchFixture(t *testing.T, overrides map[string]http.HandlerFunc) *model.State {
	t.Helper()
	p := testCachePath(t)
	_ = os.Remove(p)
	t.Cleanup(func() { _ = os.Remove(p) })

	srv := mixedFixtureServer(overrides)
	t.Cleanup(srv.Close)
	st, err := testClient(t, srv).FetchState(context.Background(), Options{
		IncludePersonal: true, ExcludeArchived: true, NoCache: true, CacheTTL: time.Minute,
	})
	if err != nil {
		t.Fatalf("FetchState: %v", err)
	}
	return st
}

func cacheSaved(t *testing.T) bool {
	t.Helper()
	_, err := os.Stat(testCachePath(t))
	return err == nil
}

func findOwner(st *model.State, name string) *model.Owner {
	for i := range st.Owners {
		if st.Owners[i].Name == name {
			return &st.Owners[i]
		}
	}
	return nil
}

func TestTestCacheIsIsolated(t *testing.T) {
	if testCacheRoot == "" {
		t.Fatal("TestMain did not set testCacheRoot")
	}
	p, err := cachePath()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p, testCacheRoot+string(os.PathSeparator)) {
		t.Fatalf("cache path %q is outside the test folder %q", p, testCacheRoot)
	}
}

// testCachePath returns the cache path, failing the test if it is outside
// the TestMain temp folder, so cleanups never delete a real cache.
func testCachePath(t *testing.T) string {
	t.Helper()
	p, err := cachePath()
	if err != nil {
		t.Fatal(err)
	}
	if testCacheRoot == "" || !strings.HasPrefix(p, testCacheRoot+string(os.PathSeparator)) {
		t.Fatalf("refusing to touch cache path %q outside the test folder", p)
	}
	return p
}

func TestFetchStateCachesCleanFetch(t *testing.T) {
	fetchFixture(t, nil)
	if !cacheSaved(t) {
		t.Fatal("a clean fetch was not cached")
	}
}

func TestFetchStateBillingErrorKeepsOrg(t *testing.T) {
	st := fetchFixture(t, map[string]http.HandlerFunc{
		"/orgs/org1/settings/billing/advanced-security": serverError,
	})
	org := findOwner(st, "org1")
	if org == nil {
		t.Fatalf("org1 dropped after a billing error; warnings=%+v", st.Warnings)
	}
	if len(org.Repos) != 1 || org.Billing.Known {
		t.Errorf("org1 repos=%d billing known=%v, want 1 repo and unknown billing", len(org.Repos), org.Billing.Known)
	}
	var billingWarn bool
	for _, w := range st.Warnings {
		if w.Owner == "org1" && w.Feature == "billing" {
			billingWarn = true
		}
	}
	if !billingWarn {
		t.Errorf("no billing warning for org1; warnings=%+v", st.Warnings)
	}
	if cacheSaved(t) {
		t.Error("a fetch with a billing error was cached")
	}
}

func TestFetchStateDoesNotCacheUnknownScan(t *testing.T) {
	st := fetchFixture(t, map[string]http.HandlerFunc{
		"/repos/org1/keeper/code-scanning/alerts": serverError,
	})
	org := findOwner(st, "org1")
	if org == nil || len(org.Repos) != 1 || org.Repos[0].CodeScan != model.ScanUnknown {
		t.Fatalf("want org1/keeper with unknown code scan; owners=%+v", st.Owners)
	}
	if cacheSaved(t) {
		t.Error("a fetch with an unknown scan result was cached")
	}
}

func TestFetchStateEmptyOwnerEncodesEmptyRepos(t *testing.T) {
	st := fetchFixture(t, nil)
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"repos":null`) {
		t.Errorf("JSON has \"repos\":null for an owner with no repos: %s", b)
	}
	me := findOwner(st, "me")
	if me == nil || me.Repos == nil {
		t.Errorf("personal owner missing or Repos is nil: %+v", me)
	}
}

func TestFetchStateRateLimitedProbeIsUnknown(t *testing.T) {
	rateLimited := map[string]http.HandlerFunc{
		"primary": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"message":"API rate limit exceeded"}`)
		},
		"retry-after": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"message":"slow down"}`)
		},
		"secondary message": func(w http.ResponseWriter, _ *http.Request) {
			// go-gh reads "message" only from a JSON body, as GitHub sends.
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"message":"You have exceeded a secondary rate limit"}`)
		},
	}
	for name, h := range rateLimited {
		t.Run(name, func(t *testing.T) {
			st := fetchFixture(t, map[string]http.HandlerFunc{
				"/repos/org1/keeper/code-scanning/alerts": h,
			})
			org := findOwner(st, "org1")
			if org == nil || len(org.Repos) != 1 || org.Repos[0].CodeScan != model.ScanUnknown {
				t.Fatalf("want a rate-limited probe to be unknown, got owners=%+v", st.Owners)
			}
			if cacheSaved(t) {
				t.Error("a fetch with a rate-limited probe was cached")
			}
		})
	}
}

func TestCachedEmptyOwnerEncodesEmptyRepos(t *testing.T) {
	testCachePath(t)
	fetchFixture(t, nil)
	st, ok := loadCache(time.Minute)
	if !ok {
		t.Fatal("clean fetch was not cached")
	}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"repos":null`) {
		t.Errorf("cached JSON has \"repos\":null: %s", b)
	}
}
