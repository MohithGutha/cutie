package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
)

func TestSavedPRsAreShownButStartNothing(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	m.width, m.height = 160, 32
	m.savedAt = time.Now().Add(-3 * time.Hour)
	p := *m.selectedPR()
	if text := ansi.Strip(m.View()); !strings.Contains(text, "saved 3h") || !strings.Contains(text, p.Title[:20]) {
		t.Fatal("the first screen should show the saved PRs and their age")
	}
	m.queue = state.Queue{p.Key()}
	if m.queueHold() == "" {
		t.Error("the review queue must wait for GitHub's first answer")
	}
	m.watches = state.Watches{}
	m, _ = press(t, m, "enter", "w")
	if len(m.inflight) != 0 || len(m.watches) != 0 {
		t.Fatalf("saved data started %v or watched %v", m.inflight, m.watches)
	}

	next, _ := m.Update(prsMsg{snap: github.Snapshot{Login: "you", Mine: m.mine, Review: m.review}})
	m, _ = press(t, next.(model), "enter")
	if !m.inflight[p.Key()] {
		t.Error("enter should start the agent once GitHub answered")
	}
}

func TestSavedTasksStartNothing(t *testing.T) {
	m := taskModel(t, config.Config{Linear: true, RepoMap: map[string]string{"api": "api"}}, tabLinear)
	m.savedTasks[tracker.Linear] = true
	m, _ = press(t, m, "enter")
	if len(m.inflight) != 0 {
		t.Fatal("a saved task started an agent")
	}
	next, _ := m.Update(tasksMsg{src: tracker.Linear, tasks: m.tasks[tracker.Linear]})
	m, _ = press(t, next.(model), "enter")
	if len(m.inflight) != 1 {
		t.Fatal("enter should start the agent once Linear answered")
	}
}

func TestRefreshKeepsTheSelectedRow(t *testing.T) {
	m := taskModel(t, config.Config{ClickUp: true}, tabReview)
	m, _ = press(t, m, "down")
	key := m.selectedPR().Key()
	now := time.Now()
	added := github.PR{Repo: "acme/new", RepoName: "new", Number: 1, Author: "zoe", Status: github.StatusReRequested, LastCommit: now, UpdatedAt: now}
	next, _ := m.Update(prsMsg{snap: github.Snapshot{Login: "you", Mine: m.mine, Review: append([]github.PR{added}, m.review...)}})
	if got := next.(model).selectedPR(); got == nil || got.Key() != key {
		t.Errorf("a new PR moved the selection from %s to %v", key, got)
	}

	m.tab, m.cursor = tabClickUp, 1
	key = m.selectedItem().task.Key()
	urgent := tracker.Task{Source: tracker.ClickUp, ID: "new", Ref: "CU-new", Priority: 1, UpdatedAt: now.Add(time.Hour)}
	next, _ = m.Update(tasksMsg{src: tracker.ClickUp, tasks: append([]tracker.Task{urgent}, slices.Clone(m.tasks[tracker.ClickUp])...)})
	if got := next.(model).selectedItem(); got == nil || got.task.Key() != key {
		t.Errorf("a new task moved the selection from %s", key)
	}
}

func TestDetailsSeenBeforeShowAtOnce(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	m.syncReadiness()
	m.cfg.Demo = false // from here on the commands would call GitHub, so none is run
	p := *m.selectedPR()
	old := *m.readiness
	old.FetchedAt = time.Now().Add(-5 * time.Hour)
	m.details = map[string]*github.Readiness{detailKey(p): &old}

	m, _ = press(t, m, "down") // never opened: the list's summary stands in
	if _, lines := m.readinessDetail(*m.selectedPR(), 100); !strings.Contains(ansi.Strip(strings.Join(lines, "\n")), "Summary; loading") {
		t.Error("a PR not seen before should show its summary while loading")
	}
	m, _ = press(t, m, "V")
	if m.approvePrompt != nil {
		t.Fatal("approval opened on a summary")
	}

	m, _ = press(t, m, "up")
	if m.readiness != &old {
		t.Fatal("the details seen before were not shown")
	}
	m, _ = press(t, m, "V")
	if m.approvePrompt != nil {
		t.Fatal("approval opened on 5 hour old details")
	}
	fresh := old
	fresh.FetchedAt = time.Now()
	t.Setenv("HOME", t.TempDir())
	next, _ := m.Update(readinessMsg{token: m.readinessToken, data: fresh})
	m, _ = press(t, next.(model), "V")
	if m.approvePrompt == nil {
		t.Fatal("fresh details should allow the approval")
	}
}
