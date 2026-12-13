package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/chadmayfield/gh-repos-hud/internal/ghclient"
	"github.com/chadmayfield/gh-repos-hud/internal/model"
)

func TestViewLoadingNilState(t *testing.T) {
	m := New(nil, ghclient.Options{}, false, 0)
	out := m.View()
	if !strings.Contains(out, "loading repo health") {
		t.Fatalf("nil-state view should show loading:\n%s", out)
	}
}

func TestViewErrorNilState(t *testing.T) {
	m := New(nil, ghclient.Options{}, false, 0)
	m.err = errors.New("kaboom")
	out := m.View()
	for _, want := range []string{"error:", "kaboom", "press q to quit"} {
		if !strings.Contains(out, want) {
			t.Fatalf("error view missing %q:\n%s", want, out)
		}
	}
}

func TestViewNormalRichState(t *testing.T) {
	m := newRichModel()
	billing := m.state.Owners[0].Billing
	m.loading = true // exercise "(refreshing...)"
	out := m.View()
	for _, want := range []string{
		"gh-repos-hud", "(refreshing...)", "sort:health",
		"v1.1.0 3/2",
		"acme", "octocat", "(personal)",
		"red-repo", "yellow-repo", "green-repo",
		"[!!]", "[~]", "[OK]",
		fmt.Sprintf("GHAS secret=%d code=%d", billing.SecretProtectionCommitters, billing.CodeSecurityCommitters),
		"REST 4900/5000", "GraphQL 4500/5000", "(cost 12 pts)",
		"cached", "1 warning(s)",
		"q quit",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("normal view missing %q:\n%s", want, out)
		}
	}
}

func TestViewLongMilestone(t *testing.T) {
	m := newRichModel()
	m.width = 100
	header := strings.Split(m.View(), "\n")[1]
	if !strings.Contains(header, "NEXT MS") || !strings.Contains(header, "PR b/h") || lipgloss.Width(header) > m.width {
		t.Fatalf("missing or clipped column heading: %q", header)
	}
	for _, ms := range []model.Milestone{
		{Title: "v1.2.0-候補版リリース", OpenIssues: 12, ClosedIssues: 30},
		{Title: "v1.2.0-1\uFE0F\u20E3-RC1", OpenIssues: 1, ClosedIssues: 2},
	} {
		m.state.Owners[0].Repos[0].NextMilestone = &ms
		row := strings.Split(m.View(), "\n")[3]
		if !utf8.ValidString(row) || lipgloss.Width(row) > m.width {
			t.Fatalf("invalid or clipped row: %q", row)
		}
		if !strings.Contains(row, "v1.2.0") || !strings.Contains(row, ms.IssueCounts()) || !strings.HasSuffix(strings.TrimSpace(row), "1/1") {
			t.Fatalf("expected intact milestone and PR counts within %d columns: %q", m.width, row)
		}
	}
}

func TestViewFilteredAndAttention(t *testing.T) {
	m := newRichModel()
	m.filter = "red"
	m.onlyAttention = true
	m.rebuildRows()
	out := m.View()
	for _, want := range []string{"/red", "[attention-only]", "red-repo"} {
		if !strings.Contains(out, want) {
			t.Fatalf("filtered/attention view missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "green-repo") {
		t.Fatalf("filtered view should not contain green-repo:\n%s", out)
	}
}

func TestViewCollapsedOrg(t *testing.T) {
	m := newRichModel()
	m.expanded["acme"] = false
	m.rebuildRows()
	out := m.View()
	if !strings.Contains(out, "[+]") {
		t.Fatalf("collapsed org should render [+] marker:\n%s", out)
	}
	if strings.Contains(out, "red-repo") {
		t.Fatalf("collapsed org should hide its repos:\n%s", out)
	}
}

func TestViewAutoRefreshPaused(t *testing.T) {
	m := New(nil, ghclient.Options{}, true, 0)
	st := richState()
	st.RateLimit.GraphQLRemaining = 10 // below lowGraphQLThreshold
	m.state = st
	m.rebuildRows()
	out := m.View()
	if !strings.Contains(out, "auto-refresh paused") {
		t.Fatalf("low-GraphQL watch view should warn about paused refresh:\n%s", out)
	}
}

func TestViewDetailPopulated(t *testing.T) {
	m := newRichModel()
	m.cursor = 1 // red-repo
	m.detailData = &model.RepoDetail{
		AheadBy: 5, AheadKnown: true,
		Alerts: []model.AlertDetail{
			{Package: "lodash", Severity: "critical", Summary: "prototype pollution"},
			{Package: "minimist", Severity: "moderate", Summary: "argument injection"},
		},
		PRs: []model.PRDetail{
			{Number: 12, Title: "bump deps"},
			{Number: 13, Title: "wip refactor", Draft: true},
		},
		MilestoneIssues: []model.IssueDetail{{Number: 4, Title: "Support Homebrew"}},
	}
	out := m.viewDetail()
	for _, want := range []string{
		"red-repo", "https://example.com/red",
		"health", "branch", "tag/release", "undeployed", "next milestone",
		"v1.1.0  (3 open, 2 closed)",
		"dependabot", "code scan", "secret scan", "open PRs",
		"open alerts:", "CRITICAL", "lodash", "MODERATE", "minimist",
		"#12", "bump deps", "#13", "(draft)",
		"milestone v1.1.0 open issues:", "#4", "Support Homebrew",
		"enter/esc back", "o open in browser", "q quit",
		"commit(s) since", // AheadKnown branch
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("detail view missing %q:\n%s", want, out)
		}
	}
}

func TestViewDetailNoAlerts(t *testing.T) {
	m := newRichModel()
	m.cursor = 1
	m.detailData = &model.RepoDetail{}
	out := m.viewDetail()
	if !strings.Contains(out, "no open alerts") {
		t.Fatalf("empty-alert detail should say so:\n%s", out)
	}
}

func TestViewDetailNilData(t *testing.T) {
	m := newRichModel()
	m.cursor = 1
	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	out := m.View()
	if !strings.Contains(out, "loading alerts + PRs") {
		t.Fatalf("loading detail should show loading line:\n%s", out)
	}
}

func TestViewDetailNonRepoCursorFallsBack(t *testing.T) {
	m := newRichModel()
	m.cursor = 0 // org row -> selectedRepo() is nil
	out := m.viewDetail()
	// Falls back to the normal list view.
	if !strings.Contains(out, "gh-repos-hud") {
		t.Fatalf("detail on a non-repo row should fall back to list view:\n%s", out)
	}
}

func TestViewDetailMilestoneStates(t *testing.T) {
	m := newRichModel()
	m.cursor = 1
	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m.detailData = &model.RepoDetail{}
	if out := m.View(); !strings.Contains(out, "milestone issues unavailable") {
		t.Fatalf("failed milestone request should be marked unavailable:\n%s", out)
	}
	m.detailData.MilestoneIssues = []model.IssueDetail{}
	if out := m.View(); !strings.Contains(out, "no open milestone issues") {
		t.Fatalf("empty milestone should show no open issues:\n%s", out)
	}
	m.selectedRepo().NextMilestone = nil
	if out := m.View(); !strings.Contains(out, "next milestone  -") || strings.Contains(out, "milestone issues") {
		t.Fatalf("repo without a milestone should omit the issue list:\n%s", out)
	}
}
