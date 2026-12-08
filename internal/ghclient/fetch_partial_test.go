package ghclient

import (
	"context"
	"encoding/json"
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
	p, err := cachePath()
	if err != nil {
		t.Fatal(err)
	}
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
	p, _ := cachePath()
	_, err := os.Stat(p)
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
	p, err := cachePath()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p, os.Getenv("HOME")) && !strings.HasPrefix(p, os.Getenv("XDG_CACHE_HOME")) {
		t.Fatalf("cache path %q is outside the test temp folder", p)
	}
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
