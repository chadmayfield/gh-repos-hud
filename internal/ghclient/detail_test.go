package ghclient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/chadmayfield/gh-repos-hud/internal/model"
)

func TestFetchRepoDetail(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/o/r/compare/aaa...bbb", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"ahead_by":3}`)
	})
	mux.HandleFunc("/repos/o/r/dependabot/alerts", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[{"html_url":"https://example/alert/1","security_advisory":{"severity":"high","summary":"bad dep"},"dependency":{"package":{"name":"left-pad"}}}]`)
	})
	mux.HandleFunc("/repos/o/r/pulls", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[{"number":7,"title":"fix things","html_url":"https://example/pull/7","draft":true}]`)
	})
	mux.HandleFunc("/repos/o/r/issues", func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query(); q.Get("milestone") != "2" || q.Get("state") != "open" {
			t.Errorf("expected open issues for milestone 2, got %s", r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, `[
			{"number":4,"title":"Support Homebrew"},
			{"number":7,"title":"fix things","pull_request":{"url":"https://api.example/pulls/7"}},
			{"number":9,"title":"Sign release"}
		]`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := testClient(t, srv)

	d := c.FetchRepoDetail(context.Background(), "o", "r", "aaa", "bbb", 2)

	if d.AheadBy != 3 || !d.AheadKnown {
		t.Errorf("ahead: got %d known=%v, want 3/true", d.AheadBy, d.AheadKnown)
	}
	if len(d.Alerts) != 1 {
		t.Fatalf("alerts = %d, want 1", len(d.Alerts))
	}
	a := d.Alerts[0]
	if a.Package != "left-pad" || a.Severity != "high" || a.Summary != "bad dep" || a.URL != "https://example/alert/1" {
		t.Errorf("alert fields wrong: %+v", a)
	}
	if len(d.PRs) != 1 {
		t.Fatalf("PRs = %d, want 1", len(d.PRs))
	}
	p := d.PRs[0]
	if p.Number != 7 || p.Title != "fix things" || p.URL != "https://example/pull/7" || !p.Draft {
		t.Errorf("PR fields wrong: %+v", p)
	}
	want := []model.IssueDetail{{Number: 4, Title: "Support Homebrew"}, {Number: 9, Title: "Sign release"}}
	if !slices.Equal(d.MilestoneIssues, want) {
		t.Errorf("issues after filtering PRs = %+v, want %+v", d.MilestoneIssues, want)
	}
}

func TestMilestoneIssuesEmptyVsUnavailable(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/o/r/issues", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("milestone") == "2" {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `[{"number":7,"pull_request":{}}]`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := testClient(t, srv)

	empty := c.FetchRepoDetail(t.Context(), "o", "r", "", "", 1)
	if empty.MilestoneIssues == nil || len(empty.MilestoneIssues) != 0 {
		t.Errorf("PR-only response should give a known empty issue list, got %#v", empty.MilestoneIssues)
	}
	failed := c.FetchRepoDetail(t.Context(), "o", "r", "", "", 2)
	if failed.MilestoneIssues != nil {
		t.Errorf("failed request should leave milestone issues unknown, got %#v", failed.MilestoneIssues)
	}
}

// TestFetchRepoDetailSameSHA covers the tagSHA==headSHA branch: nothing to
// compare, but AheadBy is known to be 0. Also verifies no issues call is made
// when milestoneNumber is 0.
func TestFetchRepoDetailSameSHA(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/o/r/dependabot/alerts", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[]`)
	})
	mux.HandleFunc("/repos/o/r/pulls", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[]`)
	})
	mux.HandleFunc("/repos/o/r/issues", func(http.ResponseWriter, *http.Request) {
		t.Error("unexpected issues request for repo without a milestone")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := testClient(t, srv)

	d := c.FetchRepoDetail(context.Background(), "o", "r", "same", "same", 0)
	if d.AheadBy != 0 || !d.AheadKnown {
		t.Errorf("same-SHA ahead: got %d known=%v, want 0/true", d.AheadBy, d.AheadKnown)
	}
}

// TestFetchRepoDetailEmptySHA covers the empty-SHA branch: nothing to compare
// and AheadBy stays unknown.
func TestFetchRepoDetailEmptySHA(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/o/r/dependabot/alerts", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[]`)
	})
	mux.HandleFunc("/repos/o/r/pulls", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[]`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := testClient(t, srv)

	d := c.FetchRepoDetail(context.Background(), "o", "r", "", "head", 0)
	if d.AheadKnown {
		t.Errorf("empty-SHA AheadKnown = true, want false")
	}
}
