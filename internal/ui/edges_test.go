package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/config"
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
	m.collapsed[m.collapseKey("acme/web")] = true
	if got := strings.Join(prItemsOrIssues(m.items()), " "); got != "[api] #3 [web]" {
		t.Fatalf("folded issues: %s", got)
	}
	m = cursorTo(t, m, isHeader("acme/api"))
	if !strings.Contains(screen(m), "#3 other") {
		t.Fatal("an unselected issue row is drawn")
	}
}

func prItemsOrIssues(its []item) []string {
	var out []string
	for _, it := range its {
		switch {
		case it.header:
			out = append(out, "["+it.label+"]")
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
	m.byName = map[string]herdr.Agent{"fix-acme_api-1": {Name: "fix-acme_api-1", Status: "idle"}}
	m.agents, m.watchedAt = []herdr.Agent{{Name: "fix-acme_api-1", Status: "idle"}}, time.Time{}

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

func TestFolderRulesPickWhereAndHowAgentsStart(t *testing.T) {
	work, side := t.TempDir(), t.TempDir()
	gitClone(t, work, "api")
	gitClone(t, side, "web")
	m, fb := newTestModel(t, config.Config{
		AgentKind: "omp", AgentArgs: []string{"--global"},
		Folders: []config.Folder{
			{Path: work, StartIn: config.StartInFolder, Agent: "claude", Args: []string{"--settings", "lean.json"}},
			{Path: side, StartIn: config.StartInClone},
		},
	})
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "fix-start.md"), []byte("work in {{.Dir}}"), 0o644)
	os.WriteFile(filepath.Join(dir, "issue-start.md"), []byte("issue in {{.Dir}}"), 0o644)
	os.WriteFile(filepath.Join(dir, "fix-followup.md"), []byte("again in {{.Dir}}"), 0o644)
	ps, err := agents.LoadPrompts(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.prompts = ps

	api := minePR("api", 1)
	m.startCmd(api, "x")()
	web := minePR("web", 2)
	web.Repo = "acme/web"
	m.startCmd(web, "x")()
	issue := github.Issue{Repo: "acme/web", RepoName: "web", Number: 3}
	m.issues = []github.Issue{issue}
	m.tab = tabIssues
	m = cursorTo(t, m, isIssue(3))
	_, cmd := m.activate()
	cmd()

	want := []startCall{
		{ws: "acme/api", tab: "fix #1", dir: work, agent: "fix-acme_api-1", kind: "claude", prompt: "work in " + filepath.Join(work, "api") + " " + agents.RepoRules, args: []string{"--settings", "lean.json"}},
		{ws: "acme/web", tab: "fix #2", dir: filepath.Join(side, "web"), agent: "fix-acme_web-2", kind: "omp", prompt: "work in " + filepath.Join(side, "web") + " " + agents.RepoRules, args: []string{"--global"}},
		{ws: "acme/web", tab: "issue #3", dir: filepath.Join(side, "web"), agent: "iss-acme_web-3", kind: "omp", prompt: "issue in " + filepath.Join(side, "web") + " " + agents.RepoRules, args: []string{"--global"}},
	}
	if len(fb.starts) != 3 {
		t.Fatalf("starts = %+v", fb.starts)
	}
	for i := range want {
		if fmt.Sprintf("%+v", fb.starts[i]) != fmt.Sprintf("%+v", want[i]) {
			t.Errorf("start %d:\n got  %+v\n want %+v", i, fb.starts[i], want[i])
		}
	}

	m.byName = map[string]herdr.Agent{"fix-acme_api-1": {Name: "fix-acme_api-1", Status: "idle"}}
	msg := m.followUpCmd(api, "fix-acme_api-1", "x")()
	if d, ok := msg.(dispatchMsg); !ok || d.err != nil || len(fb.texts) != 1 || fb.texts[0] != "again in "+filepath.Join(work, "api")+" "+agents.RepoRules {
		t.Fatalf("follow-up: %+v", msg)
	}
}

func TestAMissingCloneStopsTheStart(t *testing.T) {
	m, fb := newTestModel(t, config.Config{Folders: folders(t.TempDir())})
	msg := m.startCmd(minePR("api", 1), "x")().(dispatchMsg)
	if msg.err == nil || !strings.Contains(msg.err.Error(), "no clone of acme/api") || len(fb.starts) != 0 {
		t.Fatalf("msg %+v starts %+v", msg, fb.starts)
	}
}

func TestSameNamedReposOfDifferentOwnersStaySeparate(t *testing.T) {
	m, _ := fixture(t)
	pr := func(repo string, n int) github.PR {
		return github.PR{Repo: repo, RepoName: repo[strings.Index(repo, "/")+1:], Number: n, Author: "me", Mine: true,
			Status: github.StatusInReview, Branch: fmt.Sprint("b", n), Base: "main"}
	}
	m.mine = []github.PR{pr("work-org/docs", 1), pr("me/docs", 2), pr("acme/api", 3)}
	if got := strings.Join(prItems(m.items()), " "); got != "[api] #3 [me/docs] #2 [work-org/docs] #1" {
		t.Fatalf("groups: %s", got)
	}
	m = cursorTo(t, m, isHeader("me/docs"))
	if title, _ := m.detail(80); title != "me/docs" {
		t.Fatalf("a group's detail is titled by owner/name: %q", title)
	}
	m.collapsed[m.collapseKey("work-org/docs")] = true
	if got := strings.Join(prItems(m.items()), " "); got != "[api] #3 [me/docs] #2 [work-org/docs]" {
		t.Fatalf("folding one docs leaves the other open: %s", got)
	}

	m.grouped = false
	out := screen(m)
	mustHave(t, "ungrouped", out, "me/docs #2", "work-org/docs #1", "api #3")

	m.filter = "work-org"
	if got := strings.Join(prItems(m.items()), " "); got != "#1" {
		t.Fatalf("the filter matches the owner: %s", got)
	}

	m.filter, m.grouped = "", true
	m.tab = tabIssues
	m.issues = []github.Issue{{Repo: "work-org/docs", RepoName: "docs", Number: 7}, {Repo: "me/docs", RepoName: "docs", Number: 8}}
	if got := strings.Join(prItemsOrIssues(m.items()), " "); got != "[me/docs] #8 [work-org/docs] #7" {
		t.Fatalf("issue groups: %s", got)
	}
	m.grouped = false
	mustHave(t, "ungrouped issues", screen(m), "me/docs #8", "work-org/docs #7")
}
