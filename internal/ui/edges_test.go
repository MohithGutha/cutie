package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
)

func TestTickFiresItsMessage(t *testing.T) {
	m, _ := fixture(t)
	m.cfg.Interval = time.Millisecond
	if _, ok := m.tick(ghTickMsg{})().(ghTickMsg); !ok {
		t.Fatal("a GitHub tick should come back as ghTickMsg")
	}
}

// Two PRs claiming one branch cannot happen on GitHub; the walk still shows each PR once.
func TestStacksNeverRepeatARow(t *testing.T) {
	m, _ := fixture(t)
	pr := func(n int, branch, base string) github.PR {
		return github.PR{Repo: "acme/api", RepoName: "api", Number: n, Author: "me", Branch: branch, Base: base, Mine: true, Status: github.StatusInReview}
	}
	m.mine = []github.PR{pr(1, "x", "main"), pr(2, "x", "main"), pr(3, "y", "x")}
	got := strings.Join(prItems(m.items()), " ")
	if strings.Count(got, "#3") != 1 {
		t.Fatalf("items: %s", got)
	}
}

func TestIssuesFilterSortAndFold(t *testing.T) {
	m, _ := fixture(t)
	m.tab = tabIssues
	m.issues = []github.Issue{
		{Repo: "acme/web", RepoName: "web", Number: 1, Title: "old", UpdatedAt: t0},
		{Repo: "acme/web", RepoName: "web", Number: 2, Title: "new", UpdatedAt: t0.Add(time.Hour)},
		{Repo: "acme/api", RepoName: "api", Number: 3, Title: "other", UpdatedAt: t0},
	}
	order := func() string {
		var s []string
		for _, i := range m.visibleIssues() {
			s = append(s, fmt.Sprint(i.Number))
		}
		return strings.Join(s, ",")
	}
	if got := order(); got != "2,1,3" {
		t.Fatalf("newest first: %s", got)
	}
	m.sort = sortWaiting
	if got := order(); got != "1,3,2" {
		t.Fatalf("waiting longest first: %s", got)
	}
	m.filter = "OLD"
	if got := order(); got != "1" {
		t.Fatalf("filter: %s", got)
	}
	m.filter = ""
	m.collapsed[m.collapseKey("web")] = true
	if got := strings.Join(prItemsOrIssues(m.items()), " "); got != "[api] #3 [web]" {
		t.Fatalf("folded issues: %s", got)
	}
	m = cursorTo(t, m, isHeader("api"))
	if !strings.Contains(screen(m), "#3 other") {
		t.Fatal("an unselected issue row is drawn")
	}
}

func prItemsOrIssues(its []item) []string {
	var out []string
	for _, it := range its {
		switch {
		case it.header:
			out = append(out, "["+it.repo+"]")
		case it.issue != nil:
			out = append(out, fmt.Sprintf("#%d", it.issue.Number))
		default:
			out = append(out, fmt.Sprintf("#%d", it.pr.Number))
		}
	}
	return out
}

func TestWatchWithNothingSelected(t *testing.T) {
	m, _ := fixture(t)
	m.mine = nil
	m.status = "before"
	if m = keys(t, m, "w"); m.status != "before" || len(m.watches) != 0 {
		t.Fatalf("status %q", m.status)
	}
}

func TestWatcherReportsABrokenFollowUpPrompt(t *testing.T) {
	m, fb := fixture(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fix-followup.md"), []byte("{{.Nope}}"), 0o644); err != nil {
		t.Fatal(err)
	}
	ps, err := agents.LoadPrompts(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.prompts = ps
	p := m.mine[0]
	m.watches[p.Key()] = ""
	m.byName = map[string]herdr.Agent{"fix-api-1": {Name: "fix-api-1", Status: "idle"}}
	m.agents, m.watchedAt = []herdr.Agent{{Name: "fix-api-1", Status: "idle"}}, time.Time{}

	m = feed(t, m, prsMsg{snap: github.Snapshot{Mine: m.mine, Review: m.review}})
	if len(fb.prompts) != 0 || !m.statusErr || !strings.Contains(m.status, "Nope") {
		t.Fatalf("prompts %q status %q", fb.prompts, m.status)
	}
	if _, watched := m.watches[m.mine[1].Key()]; watched {
		t.Fatal("only the watched PR is acted on")
	}
}

func TestScrollKeepsTheCursorAndItsHeaderVisible(t *testing.T) {
	m, _ := fixture(t)
	m.height = 20
	m.mine = nil
	for n := 1; n <= 30; n++ {
		m.mine = append(m.mine, minePR("api", n))
	}
	h := m.listHeight()
	m.cursor = 25
	if off := m.scroll(); off != 25-h+1 {
		t.Fatalf("scrolling down: offset %d, want %d", off, 25-h+1)
	}
	m.offset, m.cursor = 10, 1 // row 1 sits under the header at row 0
	if off := m.scroll(); off != 0 {
		t.Fatalf("scrolling up shows the group header: offset %d", off)
	}
}
