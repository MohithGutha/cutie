package ui

import (
	"fmt"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
)

func TestRevealWorkUsesFullRepositoryIdentity(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	pr := func(owner, repo string) github.PR {
		return github.PR{Repo: owner + "/" + repo, RepoName: repo, Number: 42, Mine: true}
	}
	m.mine, m.grouped = []github.PR{pr("other", "api"), pr("acme", "api"), pr("acme", "web")}, true
	api, web := fmt.Sprintf("%d/acme/api", tabMine), fmt.Sprintf("%d/acme/web", tabMine) // groups are owner/name in the fork
	m.collapsed = map[string]bool{api: true, web: true}
	if !m.revealWork("acme/api#42") || m.tab != tabMine || m.selectedPR() == nil || m.selectedPR().Repo != "acme/api" {
		t.Fatalf("revealed %v in tab %d", m.selectedPR(), m.tab)
	}
	if m.collapsed[api] || !m.collapsed[web] {
		t.Fatalf("only the PR's own group should unfold, got %v", m.collapsed)
	}
}

func TestHistoryClickOpensExactItem(t *testing.T) {
	m := taskModel(t, config.Config{}, tabMine)
	m.width, m.height = 140, 32
	m.events = []Event{{At: time.Now(), Text: "feedback", Key: m.review[1].Key()}}
	m.history = true
	next, _ := m.Update(tea.MouseMsg{X: 2, Y: m.panels().detail.y + 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	got := next.(model)
	if got.history || got.tab != tabReview || got.selectedPR() == nil || got.selectedPR().Key() != m.review[1].Key() {
		t.Fatalf("wrong history destination: tab %d, selected %v", got.tab, got.selectedPR())
	}
}

func TestOneKeySwitchesReviewMode(t *testing.T) {
	m := taskModel(t, config.Config{Autopilot: true}, tabReview) // the fork offers autopilot only when turned on
	p := *m.selectedPR()
	for _, want := range []agents.ReviewMode{agents.Autopilot, agents.Copilot} {
		if m, _ = press(t, m, "m"); m.modeFor(p) != want {
			t.Fatalf("m left the mode at %s, want %s", m.modeFor(p), want)
		}
	}
}

func TestTabClickUsesRenderedCoordinates(t *testing.T) {
	m := taskModel(t, config.Config{Linear: true}, tabMine)
	m.width, m.height = 140, 30
	// Mine is rendered before Review.
	x := 1 + len(fmt.Sprintf(" Mine %d ", len(m.mine))) + 1
	next, _ := m.Update(tea.MouseMsg{X: x, Y: headerH + 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if got := next.(model).tab; got != tabReview {
		t.Fatalf("clicked Review and opened %d", got)
	}
}

func TestClickLinkedPRSelectsExactDestination(t *testing.T) {
	m := taskModel(t, config.Config{Issues: true}, tabIssues)
	m.width, m.height = 140, 32
	m.issues = demoIssues()
	m.mine = []github.PR{{Repo: "acme/api", RepoName: "api", Number: 431, Title: "linked", Mine: true}}
	m.review = nil
	m.cursor = 0
	// The issue has labels: title, metadata, separator, labels and comments precede the link.
	next, _ := m.Update(tea.MouseMsg{X: 2, Y: m.panels().detail.y + 1 + 5, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	got := next.(model)
	if got.tab != tabMine || got.selectedPR() == nil || got.selectedPR().Key() != "acme/api#431" {
		t.Fatalf("clicked linked PR, got tab %d and PR %v", got.tab, got.selectedPR())
	}
}

func TestClickQueueItemOpensCorrectReview(t *testing.T) {
	m := taskModel(t, config.Config{}, tabMine)
	m.width, m.height = 140, 32
	m.queue = []string{m.review[1].Key()}
	agents := m.panels().agents
	next, _ := m.Update(tea.MouseMsg{X: agents.x + 2, Y: agents.y + 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	got := next.(model)
	if got.tab != tabReview || got.selectedPR() == nil || got.selectedPR().Key() != m.review[1].Key() {
		t.Fatalf("queue click opened %v in tab %d", got.selectedPR(), got.tab)
	}
}

func TestClickFooterActionOpensMenu(t *testing.T) {
	m := taskModel(t, config.Config{}, tabMine)
	m.width, m.height = 140, 32
	next, _ := m.Update(tea.MouseMsg{X: 2, Y: headerH + m.mainH() + 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if !next.(model).actions {
		t.Fatal("clicking the Actions shortcut did not open the menu")
	}
}

func TestClickActionMenuWatchesSelectedItem(t *testing.T) {
	m := taskModel(t, config.Config{}, tabMine)
	m.width, m.height, m.actions = 140, 32, true
	m.mine = []github.PR{{Repo: "acme/api", RepoName: "api", Number: 42, Status: github.StatusNeedsWork, Mine: true}}
	// The menu lists enter, o, then w.
	next, _ := m.Update(tea.MouseMsg{X: 2, Y: m.panels().detail.y + 1 + 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if _, ok := next.(model).watches["acme/api#42"]; !ok {
		t.Fatal("clicking Watch did not watch the PR")
	}
}
