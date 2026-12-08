package ghclient

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// strictServer answers 404 for paths that start with "//", as the GitHub API
// does, instead of redirecting them the way http.ServeMux would.
func strictServer(h http.Handler) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "//") {
			http.NotFound(w, r)
			return
		}
		h.ServeHTTP(w, r)
	}))
}

func TestRestListAllFollowsEveryPage(t *testing.T) {
	var got []string
	mux := http.NewServeMux()
	mux.HandleFunc("/items", func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.RequestURI())
		page := r.URL.Query().Get("page")
		switch page {
		case "", "1":
			w.Header().Set("Link", `<https://api.github.com/items?per_page=2&page=2>; rel="next", <https://api.github.com/items?per_page=2&page=3>; rel="last"`)
		case "2":
			w.Header().Set("Link", `<https://api.github.com/items?per_page=2&page=3>; rel="next"`)
		}
		_, _ = io.WriteString(w, fmt.Sprintf(`[{"p":%q},{"p":%q}]`, page, page))
	})
	srv := strictServer(mux)
	defer srv.Close()
	c := testClient(t, srv)

	items, _, err := restListAll[struct {
		P string `json:"p"`
	}](context.Background(), c.rest, "items?per_page=2")
	if err != nil {
		t.Fatalf("restListAll: %v (requests: %q)", err, got)
	}
	if len(items) != 6 {
		t.Errorf("got %d items from requests %q, want 6 from 3 pages", len(items), got)
	}
}

func TestRestListAllStopsAtPageLimit(t *testing.T) {
	var calls int
	mux := http.NewServeMux()
	mux.HandleFunc("/loop", func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Link", `<https://api.github.com/loop?page=2>; rel="next"`)
		_, _ = io.WriteString(w, `[{}]`)
	})
	srv := strictServer(mux)
	defer srv.Close()
	c := testClient(t, srv)

	_, _, err := restListAll[struct{}](context.Background(), c.rest, "loop")
	if err == nil || calls != maxPages {
		t.Fatalf("self-referencing next link: %d requests, err=%v; want %d requests and an error", calls, err, maxPages)
	}
}

func TestRestListAllBadNextLinkIsAnError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/items", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Link", `<https://api.github.com/%zz>; rel="next"`)
		_, _ = io.WriteString(w, `[{}]`)
	})
	srv := strictServer(mux)
	defer srv.Close()
	c := testClient(t, srv)

	if _, _, err := restListAll[struct{}](context.Background(), c.rest, "items"); err == nil {
		t.Fatal("restListAll returned no error for an unparsable next link")
	}
}
