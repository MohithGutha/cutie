package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
)

// busyPR is a review PR by author in repo; base names the branch it builds on.
func busyPR(author, repo string, n int, base string) github.PR {
	return github.PR{Repo: "acme/" + repo, RepoName: repo, Number: n, Author: author,
		Branch: fmt.Sprintf("b%d", n), Base: base, Status: github.StatusToReview}
}

func rowOrder(m model) string {
	var rows []string
	for _, it := range m.items() {
		if it.header {
			rows = append(rows, "["+it.label+"]") // what the header shows
			continue
		}
		rows = append(rows, fmt.Sprintf("%d", it.pr.Number))
	}
	return strings.Join(rows, " ")
}

func TestGroupsAndPRsWithAnAgentComeFirst(t *testing.T) {
	review := []github.PR{
		busyPR("amy", "api", 1, "main"),
		busyPR("bob", "api", 2, "main"),
		busyPR("bob", "api", 3, "main"),  // reviewing
		busyPR("cat", "web", 4, "main"),  // its agent waits for you
		busyPR("dan", "web", 5, "main"),  // its agent is starting
		busyPR("eve", "web", 6, "main"),  // its agent went idle
		busyPR("fay", "web", 9, "main"),  // no agent
		busyPR("fay", "web", 7, "main"),  // no agent, so the PR built on it leaves the stack
		busyPR("fay", "web", 8, "b7"),    // reviewing, built on 7
		busyPR("gus", "api", 10, "main"), // finished
	}
	// Equal urgency and update times keep the list order, so only the agents move rows.
	agentOn := func(n int, status string) herdr.Agent {
		for _, p := range review {
			if p.Number == n {
				return herdr.Agent{Name: agents.Name(p), Status: status}
			}
		}
		t.Fatalf("no PR %d", n)
		return herdr.Agent{}
	}
	byName := map[string]herdr.Agent{}
	for _, a := range []herdr.Agent{agentOn(3, "working"), agentOn(4, "blocked"), agentOn(6, "idle"), agentOn(8, "working"), agentOn(10, "done")} {
		byName[a.Name] = a
	}
	m := model{tab: tabReview, grouped: true, byUser: true, collapsed: map[string]bool{},
		review: review, byName: byName, inflight: map[string]bool{review[4].Key(): true}}

	want := "[@bob] 3 2 [@cat] 4 [@dan] 5 [@fay] 8 9 7 [@amy] 1 [@eve] 6 [@gus] 10"
	if got := rowOrder(m); got != want {
		t.Errorf("by author\n got %s\nwant %s", got, want)
	}

	m.byUser = false // by repo: api has 3 reviewing, web has several
	want = "[api] 3 1 2 10 [web] 4 5 8 6 9 7"
	if got := rowOrder(m); got != want {
		t.Errorf("by repo\n got %s\nwant %s", got, want)
	}
}

func TestStartedReviewLeavesTheQueue(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := taskModel(t, config.Config{}, tabReview)
	m.review = []github.PR{busyPR("amy", "api", 1, "main"), busyPR("bob", "api", 2, "main"), busyPR("cat", "api", 3, "main")}
	m.queue = []string{m.review[0].Key(), m.review[1].Key(), m.review[2].Key()}
	next, _ := m.Update(agentsMsg{agents: []herdr.Agent{
		{Name: agents.Name(m.review[0]), Status: "working"},
		{Name: agents.Name(m.review[1]), Status: "idle"},
	}})
	if got := strings.Join(next.(model).queue, " "); got != "acme/api#2 acme/api#3" {
		t.Errorf("queue is %q, want only the PRs nobody is reviewing", got)
	}
}

func TestSelectionStaysOnItsRowWhenAnAgentReordersTheList(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	m.review = []github.PR{busyPR("amy", "api", 1, "main"), busyPR("bob", "api", 2, "main")}
	m.grouped, m.byUser, m.agents = true, true, []herdr.Agent{}
	m.cursor = 1 // amy's PR 1, under [@amy]
	if it := m.selectedItem(); it == nil || it.pr == nil || it.pr.Number != 1 {
		t.Fatalf("setup: selected %+v, want PR 1", it)
	}

	next, _ := m.Update(agentsMsg{agents: []herdr.Agent{{Name: agents.Name(m.review[1]), Status: "working"}}})
	m = next.(model)
	if got := rowOrder(m); got != "[@bob] 2 [@amy] 1" {
		t.Fatalf("rows %s, want bob's group first", got)
	}
	if it := m.selectedItem(); it == nil || it.pr == nil || it.pr.Number != 1 {
		t.Errorf("after the reorder the cursor is on %+v, want PR 1 still", it)
	}

	// Moving the cursor is still the user's: k moves up to the header, not back to PR 1.
	m, _ = press(t, m, "k")
	if it := m.selectedItem(); it == nil || !it.header || it.repo != "@amy" {
		t.Errorf("k from PR 1 selected %+v, want the @amy header", it)
	}
}
