package ghclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"
)

// Client wraps the gh-sourced REST and GraphQL clients. Auth comes from gh —
// no token is ever held or logged here.
type Client struct {
	rest *api.RESTClient
	gql  *api.GraphQLClient
}

// New builds a Client using the logged-in gh user's credentials.
func New() (*Client, error) {
	rest, err := api.DefaultRESTClient()
	if err != nil {
		return nil, fmt.Errorf("gh REST client (run `gh auth login`?): %w", err)
	}
	gql, err := api.DefaultGraphQLClient()
	if err != nil {
		return nil, fmt.Errorf("gh GraphQL client (run `gh auth login`?): %w", err)
	}
	return &Client{rest: rest, gql: gql}, nil
}

// errFeatureUnavailable marks a 403/404 — the feature is disabled or the token
// lacks scope. Callers degrade (show "?") instead of failing the whole run.
var errFeatureUnavailable = errors.New("feature unavailable")

// maxPages caps how many pages restListAll follows, so a Link header that
// points back at the same page cannot loop forever. Every caller asks for 50
// or 100 items a page.
const maxPages = 100

// isUnavailable reports whether err is a 403 or 404 that means the feature is
// off or the token lacks scope. GitHub also answers 403 for the primary and
// secondary rate limits, marked by x-ratelimit-remaining: 0, a retry-after
// header, or a "rate limit" message. Those are transient, not "off".
func isUnavailable(err error) bool {
	var httpErr *api.HTTPError
	if !errors.As(err, &httpErr) {
		return false
	}
	switch httpErr.StatusCode {
	case http.StatusNotFound:
		return true
	case http.StatusForbidden:
		h := httpErr.Headers
		if h.Get("Retry-After") != "" || h.Get("X-RateLimit-Remaining") == "0" {
			return false
		}
		return !strings.Contains(strings.ToLower(httpErr.Message), "rate limit")
	}
	return false
}

// restListAll GETs every page of a JSON-array endpoint, following the Link
// header, and returns the combined slice plus the final response headers
// (used for rate-limit readings).
func restListAll[T any](ctx context.Context, c *api.RESTClient, path string) ([]T, http.Header, error) {
	var out []T
	var hdr http.Header
	next := path
	for page := 1; next != ""; page++ {
		if page > maxPages {
			return out, hdr, fmt.Errorf("%s: more than %d pages", path, maxPages)
		}
		resp, err := c.RequestWithContext(ctx, http.MethodGet, next, nil)
		if err != nil {
			if isUnavailable(err) {
				return out, hdr, fmt.Errorf("%s: %w", next, errFeatureUnavailable)
			}
			return out, hdr, err
		}
		hdr = resp.Header
		var items []T
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return out, hdr, fmt.Errorf("read %s: %w", next, err)
		}
		if len(body) > 0 {
			if err := json.Unmarshal(body, &items); err != nil {
				return out, hdr, fmt.Errorf("decode %s: %w", next, err)
			}
		}
		out = append(out, items...)
		if next, err = nextPageLink(resp.Header.Get("Link")); err != nil {
			return out, hdr, fmt.Errorf("%s: %w", path, err)
		}
	}
	return out, hdr, nil
}

// restGet decodes a single JSON object endpoint, degrading on 403/404.
func restGet[T any](ctx context.Context, c *api.RESTClient, path string) (T, error) {
	var v T
	resp, err := c.RequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		if isUnavailable(err) {
			return v, fmt.Errorf("%s: %w", path, errFeatureUnavailable)
		}
		return v, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return v, fmt.Errorf("read %s: %w", path, err)
	}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &v); err != nil {
			return v, fmt.Errorf("decode %s: %w", path, err)
		}
	}
	return v, nil
}

// nextPageLink returns the rel="next" target of a Link header as a path
// relative to the API base URL, or "" when there is no next page. The link's
// scheme and host are dropped: go-gh joins the path with its own configured
// base, so a Link header can never send a request, or the token, to another
// host. The leading "/" and a GHES "api/v3/" prefix are removed because the
// base URL already ends in them. A next link that cannot be parsed is an
// error, not the end of the list.
func nextPageLink(link string) (string, error) {
	rest := link
	for {
		open := strings.IndexByte(rest, '<')
		if open < 0 {
			return "", nil
		}
		end := strings.IndexByte(rest[open:], '>')
		if end < 0 {
			return "", nil
		}
		raw := rest[open+1 : open+end]
		rest = rest[open+end+1:]
		params := rest
		if i := strings.IndexByte(rest, '<'); i >= 0 {
			params = rest[:i]
		}
		if !strings.Contains(params, `rel="next"`) {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil {
			return "", fmt.Errorf("next page link: %w", err)
		}
		p := strings.TrimPrefix(u.EscapedPath(), "/")
		p = strings.TrimPrefix(p, "api/v3/")
		if p == "" {
			return "", fmt.Errorf("next page link %q has no path", raw)
		}
		if u.RawQuery != "" {
			p += "?" + u.RawQuery
		}
		return p, nil
	}
}
