package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/chadmayfield/gh-repos-hud/internal/model"
)

func TestTagOrDash(t *testing.T) {
	if got := tagOrDash(""); got != "-" {
		t.Errorf("tagOrDash(\"\")=%q want -", got)
	}
	if got := tagOrDash("v1.2.3"); got != "v1.2.3" {
		t.Errorf("tagOrDash(v1.2.3)=%q", got)
	}
}

func TestSetVersionInfo(t *testing.T) {
	SetVersionInfo("1.2.3", "abc123", "2026-01-01")
	if info.Version != "1.2.3" || info.Commit != "abc123" || info.Date != "2026-01-01" {
		t.Errorf("version info not set: %+v", info)
	}
	if rootCmd.Version != "1.2.3" {
		t.Errorf("rootCmd.Version=%q", rootCmd.Version)
	}
}

func TestRenderText(t *testing.T) {
	st := &model.State{
		Owners: []model.Owner{{
			Name:    "acme",
			Billing: model.Billing{Known: true, SecretProtectionCommitters: 3, CodeSecurityCommitters: 2},
			Repos: []model.Repo{
				{Name: "api", Private: true, ShortSHA: "abc1234", CI: model.CISuccess, LatestTag: "v1.0.0",
					Dependabot: model.AlertCounts{High: 1}, CodeScan: model.ScanOn, CodeScanning: 2,
					SecretScan: model.ScanOff, Health: model.HealthRed,
					NextMilestone: &model.Milestone{Title: "v1.1.0", Number: 2, ClosedIssues: 2},
					PRs:           model.PRStats{Bot: 1, Human: 2}},
				{Name: "site", Private: false, ShortSHA: "def5678", CI: model.CINone, Untagged: true,
					CodeScan: model.ScanUnknown, SecretScan: model.ScanOn, Health: model.HealthGreen},
			},
		}},
		Warnings:  []model.Warning{{Owner: "acme", Feature: "billing", Reason: "no GHAS"}},
		RateLimit: model.RateLimit{RESTRemaining: 4990, RESTLimit: 5000, GraphQLRemaining: 4900, GraphQLLimit: 5000, GraphQLCost: 5},
	}
	var buf bytes.Buffer
	if err := renderText(&buf, st); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	billing := st.Owners[0].Billing
	for _, want := range []string{
		"acme", fmt.Sprintf("GHAS: secret=%d code=%d", billing.SecretProtectionCommitters, billing.CodeSecurityCommitters),
		"NEXT MS", "api", "site (pub)", "v1.0.0", "v1.1.0 0/2",
		"off", "untagged", "1 warning(s)", "no GHAS", "rate: REST 4990/5000", "cost 5 pts",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("renderText output missing %q\n---\n%s", want, out)
		}
	}
}

func TestResolveOptionsDefaults(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // no config file -> defaults
	opts, interval, port := resolveOptions(rootCmd)
	if !opts.IncludePersonal || !opts.ExcludeArchived {
		t.Errorf("resolveOptions defaults wrong: %+v", opts)
	}
	if interval == 0 || port == 0 {
		t.Errorf("interval/port should be non-zero: %v %d", interval, port)
	}
}

func TestResolveOptionsArchived(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	flagArchived = true
	t.Cleanup(func() { flagArchived = false })
	opts, _, _ := resolveOptions(rootCmd)
	if opts.ExcludeArchived {
		t.Error("--archived should set ExcludeArchived=false")
	}
}

// failOnce fails only write number n+1. Writes before and after it
// succeed, so a skipped error check shows up as extra writes.
type failOnce struct {
	n, writes int
}

var errWrite = errors.New("write failed")

func (f *failOnce) Write(p []byte) (int, error) {
	f.writes++
	if f.writes == f.n+1 {
		return 0, errWrite
	}
	return len(p), nil
}

func TestRenderTextStopsAtFirstWriteError(t *testing.T) {
	st := &model.State{
		Owners:   []model.Owner{{Name: "acme", Repos: []model.Repo{{Name: "api", Private: true}}}},
		Warnings: []model.Warning{{Owner: "acme", Feature: "billing", Reason: "no GHAS"}},
	}
	// Count the writes a successful render makes, then fail at each one.
	ok := &failOnce{n: 1 << 30}
	if err := renderText(ok, st); err != nil {
		t.Fatal(err)
	}
	if ok.writes == 0 {
		t.Fatal("renderText made no writes")
	}
	for n := 0; n < ok.writes; n++ {
		w := &failOnce{n: n}
		err := renderText(w, st)
		if !errors.Is(err, errWrite) {
			t.Errorf("write %d of %d failed, renderText returned %v, want errWrite", n+1, ok.writes, err)
		}
		if w.writes != n+1 {
			t.Errorf("write %d of %d failed, renderText kept writing (%d writes), want it to stop", n+1, ok.writes, w.writes)
		}
	}
}
