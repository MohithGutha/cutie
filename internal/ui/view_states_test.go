package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/omp"
	"github.com/rohansharmasitoula/cutie/internal/usage"
)

func screen(m model) string { return ansi.Strip(m.View()) }

func lines(ls []string) string { return ansi.Strip(strings.Join(ls, "\n")) }

func mustHave(t *testing.T, where, text string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(text, w) {
			t.Errorf("%s lacks %q:\n%s", where, w, text)
		}
	}
}

func TestHeaderAndFooterStates(t *testing.T) {
	m, _ := fixture(t)
	m.paused, m.agents = true, []herdr.Agent{{Status: "blocked"}}
	mustHave(t, "header", screen(m), "⏸ watchers paused", "⟳ now", "▲ 1 need you")
	m.loading = true
	mustHave(t, "header", screen(m), "⟳ refreshing")

	m.status, m.statusErr = "it broke", true
	mustHave(t, "footer", screen(m), " it broke")

	m.mode = inputFilter
	mustHave(t, "footer", screen(m), "enter keep · esc clear")
	m.mode = inputPrompt
	m = cursorTo(t, m, isPR(1))
	mustHave(t, "footer", screen(m), "→ fix-acme_api-1", "enter send · esc cancel")
	m = cursorTo(t, m, isHeader("acme/api"))
	mustHave(t, "footer", screen(m), " →  ")
}

func TestListStates(t *testing.T) {
	m, _ := fixture(t)
	bot := minePR("api", 9)
	bot.IsBot = true
	m.mine = append(m.mine, bot)
	m.filter = "api"
	mustHave(t, "list", screen(m), "PRs · sort urgent · by repo · filter “api”", "1 hidden", "1 need you", "1 to review")

	m.filter = ""
	m.collapsed[m.collapseKey("acme/api")] = true
	m = cursorTo(t, m, isHeader("acme/api"))
	mustHave(t, "list", screen(m), "▸ api")

	m.collapsed = map[string]bool{}
	m.grouped = false
	m.mine[0].CI = ""
	m.inflight[m.mine[0].Key()] = true
	old := minePR("api", 2)
	old.LastCommit = time.Now().Add(-4 * 24 * time.Hour)
	m.mine[1] = old
	m = cursorTo(t, m, isPR(1))
	mustHave(t, "list", screen(m), "api #1", "◌ starting", "4d")
	m.mine[1].LastCommit = time.Now().Add(-30 * time.Hour)
	mustHave(t, "list", screen(m), "1d")

	m.tab = tabReview
	mustHave(t, "list", screen(m), "@bob")

	m.tab = tabIssues
	m = cursorTo(t, m, isIssue(3))
	mustHave(t, "issues", screen(m), "Issues assigned to you · sort urgent", "web #3", "bug", "💬2", "@ann")
	m.grouped = true
	m = cursorTo(t, m, isIssue(3))
	mustHave(t, "issues", screen(m), "#3 Bug")

	m.issues = nil
	mustHave(t, "issues", screen(m), "nothing here")
	m.refreshed = time.Time{}
	mustHave(t, "issues", screen(m), "loading from GitHub…")
}

func TestDetailStates(t *testing.T) {
	m, _ := fixture(t)
	w := 80

	m.help = true
	if title, l := m.detail(w); title != "Help" || !strings.Contains(lines(l), "CUTIE_GUARD") {
		t.Fatalf("help: %s", lines(l))
	}
	m.help = false

	m.mine, m.review = nil, nil
	if title, l := m.detail(w); title != "Detail" || !strings.Contains(lines(l), "select a PR or issue") {
		t.Fatalf("empty: %s %s", title, lines(l))
	}

	m, _ = fixture(t)
	m.byName = map[string]herdr.Agent{"fix-acme_api-1": {Name: "fix-acme_api-1", Status: "working", Cost: 1.5}}
	_, l := m.detail(w) // cursor 0: the api header
	mustHave(t, "repo summary", lines(l), "needs work", "in review", "agents on this repo's PRs: $1.50")

	p := &m.mine[0]
	p.Decision, p.Branch, p.Base = "CHANGES_REQUESTED", "feat", "main"
	p.Checks = []github.Check{{Name: "unit", State: github.CheckPass}, {Name: "lint", State: github.CheckFail},
		{Name: "e2e", State: github.CheckPending}, {Name: "docs", State: github.CheckSkip}}
	p.Reviewers = []github.Reviewer{{Login: "ann", State: "APPROVED"}, {Login: "bob", State: "CHANGES_REQUESTED"},
		{Login: "cy", State: "COMMENTED"}, {Login: "dee", State: "REQUESTED"}, {Login: "eve", State: "DISMISSED"}}
	p.Threads = []github.Thread{{Author: "bob", Path: "a.go", Line: 3, Body: "why\nthis?"}, {Author: "ann", Path: "b.go", OnReviewer: true}}
	m.watches[p.Key()] = ""
	m.tail, m.tailFor = []string{"running tests"}, "fix-acme_api-1"
	m = cursorTo(t, m, isPR(1))
	title, l := m.detail(w)
	if title != "acme/api #1" {
		t.Fatalf("title %q", title)
	}
	mustHave(t, "PR detail", lines(l), "feat → main", "changes requested", "last push", "◉ watching",
		"Checks ✓ 1  ✗ 1  • 1  lint", "Reviewers ann ✓ · bob ✗ · cy 💬 · dee ⏳ · eve –", "Agent fix-acme_api-1 ● working · $1.50", "› running tests",
		"Unresolved threads (2) · 1 waiting on the reviewer (replied or re-requested)", "a.go:3", "“why this?”", "↩ ann")

	m.byName = map[string]herdr.Agent{}
	m.inflight[p.Key()] = true
	_, l = m.detail(w)
	mustHave(t, "starting", lines(l), "Agent fix-acme_api-1 starting…")
	delete(m.inflight, p.Key())
	_, l = m.detail(w)
	mustHave(t, "mine", lines(l), "starts an orchestrator as fix-acme_api-1")

	m = cursorTo(t, m, isPR(2))
	if _, l = m.detail(w); strings.Contains(lines(l), "starts") {
		t.Fatalf("an in-review PR offers no agent: %s", lines(l))
	}

	m.tab = tabReview
	m = cursorTo(t, m, isPR(5))
	_, l = m.detail(w)
	mustHave(t, "review", lines(l), "starts a reviewer as rev-acme_api-5")

	m.tab = tabIssues
	m = cursorTo(t, m, isHeader("acme/web"))
	_, l = m.detail(w)
	mustHave(t, "issue group", lines(l), "1 issue(s) assigned to you")
	m.issues[0].Body = "Steps:\r\n1. open it"
	m = cursorTo(t, m, isIssue(3))
	title, l = m.detail(w)
	if title != "acme/web #3" {
		t.Fatalf("title %q", title)
	}
	mustHave(t, "issue", lines(l), "Bug", "@ann", "bug", "2 comment(s)", "Description", "1. open it", "starts")
	m.issues[0].Labels, m.issues[0].Body = nil, ""
	if _, l = m.detail(w); strings.Contains(lines(l), "Description") {
		t.Fatal("no body, no description")
	}
}

func TestSidePanels(t *testing.T) {
	m, _ := fixture(t)
	if got := lines(m.agentsBody(40)); !strings.Contains(got, "no agents running") {
		t.Fatal(got)
	}
	m.agents = []herdr.Agent{{Kind: "x", PaneID: "p1", Status: "weird"}, {Name: "b", Status: "working", Cost: 2}, {Name: "c", Status: "odd"}}
	got := strings.Split(lines(m.agentsBody(40)), "\n")
	if !strings.Contains(got[0], "total $2.00") || !strings.Contains(got[1], "b") {
		t.Fatalf("known states first: %q", got)
	}

	m.cfg.HasOmp = false
	mustHave(t, "claude", lines(m.tokensBody(40)), "which is not installed")
	m.cfg.HasOmp = true
	mustHave(t, "claude", lines(m.tokensBody(40)), "plan limits loading…", "next check soon", "usage loading…")

	m.limits = []omp.Limit{{Window: "5h", Used: 0.9, ResetsAt: time.Now().Add(time.Hour)}}
	m.paused = true
	m.stats = &usage.Stats{Cost: 10, Tokens: 5000, HourlyTokens: make([]int64, 60),
		Models:  []usage.Share{{Name: "opus-4", Cost: 9.95}, {Name: "haiku-4", Cost: 0.05}},
		Folders: []usage.Share{{Name: "a", Cost: 4}, {Name: "b", Cost: 3}, {Name: "c", Cost: 2}, {Name: "d", Cost: 1}}}
	body := lines(m.tokensBody(40))
	mustHave(t, "claude", body, "90%", "⏸ watchers paused (5h ≥ 85%)", "$10.00 · 5K tokens", "opus 99%")
	if strings.Contains(body, "haiku") || strings.Contains(body, "$1.00") || !strings.Contains(body, "$2.00") {
		t.Fatalf("shares under 1%% and folders past 3 are left out:\n%s", body)
	}
	m.paused, m.watchedAt = false, time.Now()
	mustHave(t, "claude", lines(m.tokensBody(40)), "next check in 29m")
	m.stats = &usage.Stats{}
	if strings.Contains(lines(m.tokensBody(40)), "opus") {
		t.Fatal("no cost, no model split")
	}

	m.events = nil
	mustHave(t, "activity", lines(m.activityBody(80)), "quiet so far")
	m.events = []Event{{time.Now(), EventGood, "good"}, {time.Now(), EventBad, "bad"}, {time.Now(), EventInfo, "info"}}
	mustHave(t, "activity", lines(m.activityBody(80)), "good", "bad", "info")
}

func TestLayoutEdges(t *testing.T) {
	m, _ := fixture(t)
	m.sizes.Activity = 9
	if m.activityH() != 9 {
		t.Fatalf("a dragged activity height is kept: %d", m.activityH())
	}
	if panel("t", nil, 3, 5, false) != "" || panel("t", nil, 10, 1, false) != "" {
		t.Fatal("a panel too small to draw is empty")
	}
	if usageColor(0.9) != cBad || usageColor(0.7) != cWarn || usageColor(0.1) != cGood {
		t.Fatal("usage colours")
	}
	if got := ansi.Strip(sparkline([]int64{1, 2, 3, 8}, 2)); got != "▃█" {
		t.Fatalf("a sparkline keeps the newest values: %q", got)
	}
}

func TestAddEventsKeepsTheNewest(t *testing.T) {
	m, _ := fixture(t)
	for i := range maxEvents + 5 {
		m.addEvents(Event{Text: strings.Repeat("x", i)})
	}
	if len(m.events) != maxEvents || len(m.events[0].Text) != maxEvents+4 {
		t.Fatalf("events %d", len(m.events))
	}
}
