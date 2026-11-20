package ui

import (
	"sort"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
)

func texts(evs []Event) []string {
	var out []string
	for _, e := range evs {
		out = append(out, e.Text)
	}
	sort.Strings(out)
	return out
}

func TestPREvents(t *testing.T) {
	now := time.Now()
	base := func(n int, mine bool) github.PR {
		return github.PR{Repo: "acme/api", RepoName: "api", Number: n, Mine: mine, Author: "bob", HeadOID: "h1", CI: "PENDING", Status: github.StatusInReview}
	}
	feedback, pushed, failed, passed, approved, closed, quiet := base(1, true), base(2, false), base(3, true), base(4, true), base(5, true), base(6, true), base(7, true)
	prev := map[string]github.PR{}
	for _, p := range []github.PR{feedback, pushed, failed, passed, approved, closed, quiet} {
		prev[p.Key()] = p
	}

	feedback.LastFeedback = now
	pushed.HeadOID = "h2"
	failed.CI = "FAILURE"
	passed.CI = "SUCCESS"
	approved.Status = github.StatusApproved
	stillPending := quiet
	stillPending.CI = "EXPECTED" // a CI change that is neither pass nor fail is not news
	newReview, newMine := base(8, false), base(9, true)
	next := map[string]github.PR{}
	for _, p := range []github.PR{feedback, pushed, failed, passed, approved, stillPending, newReview, newMine} {
		next[p.Key()] = p
	}

	evs := PREvents(prev, next, now)
	want := []string{"@bob pushed to api #2", "CI failed on api #3", "CI passed on api #4", "api #5 approved",
		"api #6 merged or closed", "new review feedback on api #1", "review wanted on api #8 by @bob"}
	got := texts(evs)
	if len(got) != len(want) {
		t.Fatalf("events:\n got  %q\n want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events:\n got  %q\n want %q", got, want)
		}
	}
	kinds := map[string]EventKind{}
	for _, e := range evs {
		kinds[e.Text] = e.Kind
	}
	if kinds["CI failed on api #3"] != EventBad || kinds["CI passed on api #4"] != EventGood || kinds["new review feedback on api #1"] != EventBad || kinds["api #5 approved"] != EventGood {
		t.Fatalf("kinds = %v", kinds)
	}
}

func TestAgentEvents(t *testing.T) {
	prev := []herdr.Agent{
		{Name: "a", PaneID: "1", Status: "working"},
		{Name: "b", PaneID: "2", Status: "working"},
		{Name: "c", PaneID: "3", Status: "idle"},
		{Name: "d", PaneID: "4", Status: "idle"},
		{Name: "e", PaneID: "5", Status: "working"},
	}
	next := []herdr.Agent{
		{Name: "a", PaneID: "1", Status: "blocked"}, // needs you
		{Name: "b", PaneID: "2", Status: "done"},    // finished
		{Name: "c", PaneID: "3", Status: "idle"},    // unchanged
		{Name: "d", PaneID: "4", Status: "working"}, // started work: not news
		{Name: "e", PaneID: "5", Status: "idle"},    // finished
		{Name: "new", PaneID: "9", Status: "blocked"},
	}
	evs, blocked := AgentEvents(prev, next, time.Now())
	got := texts(evs)
	if len(got) != 3 || got[0] != "a is waiting for you" || got[1] != "b finished" || got[2] != "e finished" {
		t.Fatalf("events = %q", got)
	}
	if len(blocked) != 1 || blocked[0].Name != "a" {
		t.Fatalf("blocked = %+v (a new pane is not a change)", blocked)
	}
}
