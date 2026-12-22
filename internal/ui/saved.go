package ui

import (
	"maps"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
)

// cutie opens on what the last run saved, then asks GitHub and the trackers. Saved data is
// for reading only: no agent starts from it, the review queue and watchers wait for the
// first answer, and an approval needs fresh details.

// savedData is the last run's lists and PR details.
type savedData struct {
	prs     github.Snapshot
	at      time.Time // when prs was fetched; zero without a saved copy
	tasks   map[tracker.Source][]tracker.Task
	details map[string]*github.Readiness
}

func prCache() string { return state.CachePath("prs.json") }

func detailCache() string { return state.CachePath("details.json") }

func taskCache(src tracker.Source) string { return state.CachePath("tasks-" + string(src) + ".json") }

func (b *liveBackend) Saved() savedData {
	s := savedData{tasks: map[tracker.Source][]tracker.Task{}}
	s.prs, s.at = b.gh.Saved()
	state.LoadCache(detailCache(), &s.details)
	for src := range b.trackers {
		var ts []tracker.Task
		if state.LoadCache(taskCache(src), &ts) {
			s.tasks[src] = ts
		}
	}
	return s
}

func (b *demoBackend) Saved() savedData { return savedData{} }

// onlySavedPRs reports whether the PRs and issues on screen are still the saved ones.
func (m model) onlySavedPRs() bool { return m.refreshed.IsZero() && !m.savedAt.IsZero() }

// selectAgain moves the cursor to the row that was selected before, if it is still listed.
func (m *model) selectAgain(was *item) {
	if was == nil {
		return
	}
	w, _ := was.work()
	for i, it := range m.items() {
		if x, _ := it.work(); it.header == was.header && x.key == w.key && (!it.header || it.repo == was.repo) {
			m.cursor = i
			return
		}
	}
}

// pruneDetails forgets the details of PRs that closed or got a new commit.
func (m *model) pruneDetails() {
	open := map[string]bool{}
	for _, p := range m.allPRs() {
		open[detailKey(p)] = true
	}
	maps.DeleteFunc(m.details, func(k string, _ *github.Readiness) bool { return !open[k] })
}

// detailKey is the PR and commit its details belong to.
func detailKey(p github.PR) string { return p.Key() + ":" + p.HeadOID }

// saveDetails writes the PR details for the next start.
func (m model) saveDetails() tea.Cmd {
	if m.cfg.Demo {
		return nil
	}
	details := maps.Clone(m.details) // the write runs beside the dashboard
	return func() tea.Msg {
		_ = state.SaveCache(detailCache(), details)
		return nil
	}
}
