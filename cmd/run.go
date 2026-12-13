package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"github.com/chadmayfield/gh-repos-hud/internal/ghclient"
	"github.com/chadmayfield/gh-repos-hud/internal/model"
	"github.com/chadmayfield/gh-repos-hud/internal/tui"
)

func runRoot(ctx context.Context, opts ghclient.Options, interval time.Duration) error {
	// Demo mode renders a synthetic snapshot and never calls the API, so it
	// doesn't need a gh-authenticated client.
	var client *ghclient.Client
	if !opts.Demo {
		var err error
		client, err = ghclient.New()
		if err != nil {
			return err
		}
	}

	// Interactive TUI by default; --json / --plain (or a non-TTY stdout) take
	// the non-interactive paths and fetch once up front.
	if !flagJSON && !flagPlain && isTTY() {
		m := tui.New(client, opts, flagWatch, interval)
		m.SetOnlyAttention(flagOnlyAttention)
		return tui.Run(m)
	}

	state, err := client.FetchState(ctx, opts)
	if err != nil {
		return err
	}
	if flagJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(state)
	}
	return renderText(os.Stdout, state)
}

func isTTY() bool {
	fi, err := os.Stdout.Stat()
	return err == nil && (fi.Mode()&os.ModeCharDevice) != 0
}

func renderText(w io.Writer, st *model.State) error {
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	for _, o := range st.Owners {
		label := o.Name
		if o.IsUser {
			label += " (personal)"
		}
		if o.Billing.Known && (o.Billing.SecretProtectionCommitters > 0 || o.Billing.CodeSecurityCommitters > 0) {
			label += fmt.Sprintf("  GHAS: secret=%d code=%d", o.Billing.SecretProtectionCommitters, o.Billing.CodeSecurityCommitters)
		}
		if _, err := fmt.Fprintf(w, "\n%s\n", label); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(tw, "  HEALTH\tREPO\tCI\tSHA\tTAG\tDEP(C/H/M/L)\tCODE\tSECRET\tUNDEP\tNEXT MS\tPR(bot/hum)"); err != nil {
			return err
		}
		for _, r := range o.Repos {
			name := r.Name
			if !r.Private {
				name += " (pub)"
			}
			milestone := "-"
			if ms := r.NextMilestone; ms != nil {
				milestone = ms.Title + " " + ms.IssueCounts()
			}
			if _, err := fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\t%s\t%d/%d/%d/%d\t%s\t%s\t%s\t%s\t%d/%d\n",
				r.StatusGlyph(), name, r.CI.Short(), r.ShortSHA, tagOrDash(r.LatestTag),
				r.Dependabot.Critical, r.Dependabot.High, r.Dependabot.Moderate, r.Dependabot.Low,
				r.CodeScan.Cell(r.CodeScanning), r.SecretScan.Cell(r.SecretScanning),
				r.UndeployedLabel(), milestone, r.PRs.Bot, r.PRs.Human); err != nil {
				return err
			}
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}
	if len(st.Warnings) > 0 {
		if _, err := fmt.Fprintf(w, "\n%d warning(s):\n", len(st.Warnings)); err != nil {
			return err
		}
		for _, wn := range st.Warnings {
			if _, err := fmt.Fprintf(w, "  %s/%s: %s\n", wn.Owner, wn.Feature, wn.Reason); err != nil {
				return err
			}
		}
	}
	cache := ""
	if st.FromCache {
		cache = fmt.Sprintf("  [cached %s ago; --no-cache to refresh]", time.Since(st.FetchedAt).Round(time.Second))
	}
	cost := ""
	if st.RateLimit.GraphQLCost > 0 {
		cost = fmt.Sprintf(" (cost %d pts)", st.RateLimit.GraphQLCost)
	}
	_, err := fmt.Fprintf(w, "\nrate: REST %d/%d  GraphQL %d/%d%s%s\n",
		st.RateLimit.RESTRemaining, st.RateLimit.RESTLimit,
		st.RateLimit.GraphQLRemaining, st.RateLimit.GraphQLLimit, cost, cache)
	return err
}

func tagOrDash(t string) string {
	if t == "" {
		return "-"
	}
	return t
}
