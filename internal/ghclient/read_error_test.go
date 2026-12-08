package ghclient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chadmayfield/gh-repos-hud/internal/model"
)

// truncated sends a 200 that promises more bytes than it sends, then drops
// the connection, like a network failure partway through a response.
func truncated(sent string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, sent)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		panic(http.ErrAbortHandler) // closes the connection without finishing the body
	}
}

func TestRepoScanStateReadError(t *testing.T) {
	tests := []struct {
		name string
		sent string
	}{
		{"connection drops before the body", ""},
		{"connection drops partway through the body", `[{},`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("/repos/o/r/code-scanning/alerts", truncated(tt.sent))
			srv := httptest.NewServer(mux)
			defer srv.Close()
			c := testClient(t, srv)

			state, count := c.repoScanState(context.Background(), "o", "r", "code-scanning")
			if state != model.ScanUnknown || count != 0 {
				t.Errorf("got %v/%d, want %v/0", state, count, model.ScanUnknown)
			}
		})
	}
}

func TestRestListAllReadErrorOnLaterPage(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/items", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			truncated("")(w, r)
			return
		}
		w.Header().Set("Link", `<https://api.github.com/items?page=2>; rel="next"`)
		_, _ = io.WriteString(w, `[{},{}]`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := testClient(t, srv)

	items, _, err := restListAll[struct{}](context.Background(), c.rest, "items")
	if err == nil {
		t.Fatalf("restListAll returned %d items and no error, want a read error", len(items))
	}
}

func TestRestGetReadError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/o/r/compare/a...b", truncated(""))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := testClient(t, srv)

	cmp, err := restGet[ghCompare](context.Background(), c.rest, "repos/o/r/compare/a...b")
	if err == nil {
		t.Fatalf("restGet returned %+v and no error, want a read error", cmp)
	}
}
