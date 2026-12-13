package tui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/chadmayfield/gh-repos-hud/internal/ghclient"
	"github.com/chadmayfield/gh-repos-hud/internal/model"
)

type stateLoadedMsg struct {
	state         *model.State
	refreshDetail *detailRequest // pane open when the user pressed r
}
type errMsg struct{ err error }
type tickMsg struct{}

type detailRequest struct {
	owner, name     string
	tagSHA, headSHA string
	milestone       model.Milestone
}

type detailLoadedMsg struct {
	request *detailRequest
	detail  model.RepoDetail
}

// detailCmd lazily fetches per-repo detail (exact ahead_by, alerts, PRs, and
// next-milestone open issues).
func detailCmd(ctx context.Context, client *ghclient.Client, req *detailRequest) tea.Cmd {
	return func() tea.Msg {
		if ctx.Err() != nil {
			return nil
		}
		detail := client.FetchRepoDetail(ctx, req.owner, req.name, req.tagSHA, req.headSHA, req.milestone.Number)
		return detailLoadedMsg{request: req, detail: detail}
	}
}

// loadCmd fetches a fresh snapshot off the UI thread.
func loadCmd(client *ghclient.Client, opts ghclient.Options, refreshDetail *detailRequest) tea.Cmd {
	return func() tea.Msg {
		st, err := client.FetchState(context.Background(), opts)
		if err != nil {
			return errMsg{err}
		}
		return stateLoadedMsg{state: st, refreshDetail: refreshDetail}
	}
}

// tickCmd schedules the next auto-refresh.
func tickCmd(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return tickMsg{} })
}

// freshOpts returns a copy that bypasses the cache (for explicit refresh / watch
// ticks — the user wants new data, not the cached snapshot).
func freshOpts(o ghclient.Options) ghclient.Options {
	o.NoCache = true
	return o
}
