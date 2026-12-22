package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/omp"
	"github.com/rohansharmasitoula/cutie/internal/state"
)

// reviewPR is a PR you review in acme/<repo>, in status st.
func reviewPR(repo string, n int, st github.Status) github.PR {
	return github.PR{Repo: "acme/" + repo, RepoName: repo, Number: n, Author: "bob", Status: st, HeadOID: "h1",
		URL: "https://github.com/acme/" + repo + "/pull/" + string(rune('0'+n)), Branch: "b", Base: "main", MyLastReview: t0}
}

func queueModel(t *testing.T) (model, *fakeBackend) {
	t.Helper()
	root := t.TempDir()
	gitClone(t, root, "api")
	m, fb := newTestModel(t, config.Config{Folders: folders(root), AgentKind: "claude", Guard: 0.85})
	m.refreshed = time.Now()
	return m, fb
}

func TestQueueHold(t *testing.T) {
	m, _ := queueModel(t)
	p := reviewPR("api", 5, github.StatusToReview)
	m.review = []github.PR{p}
	m.queue = state.Queue{p.Key()} // its agent is not open: the cap holds it
	if h := m.queueHold(); h != "" {
		t.Fatalf("nothing in the way: %q", h)
	}
	cases := []struct {
		name string
		set  func(m *model)
		want string
	}{
		{"before the first refresh", func(m *model) { m.refreshed = time.Time{} }, "loading"},
		{"spending guard", func(m *model) { m.paused = true }, "held by the spending guard"},
		{"a review starting", func(m *model) { m.inflight[p.Key()] = true }, "starting rev-acme_api-5"},
		{"a review working", func(m *model) { m.agents = []herdr.Agent{{Name: "rev-acme_web-1", Status: "working"}} }, "waiting for rev-acme_web-1 (working)"},
		{"a review waiting for you", func(m *model) { m.agents = []herdr.Agent{{Name: "rev-acme_web-1", Status: "blocked"}} }, "waiting for rev-acme_web-1 (blocked)"},
		{"settling after a start", func(m *model) { m.queueAfter = time.Now().Add(9 * time.Second) }, "next in 9s"},
		{"at agents.max_running", func(m *model) {
			m.cfg.MaxAgents = 2
			m.byName = map[string]herdr.Agent{"fix-acme_api-1": {Status: "idle"}, "rev-acme_web-1": {Status: "idle"}}
		}, "held: 2 agents open (agents.max_running)"},
	}
	for _, c := range cases {
		mm := m
		mm.inflight = map[string]bool{}
		c.set(&mm)
		if h := mm.queueHold(); !strings.HasPrefix(h, strings.TrimSuffix(c.want, "9s")) {
			t.Errorf("%s: %q, want %q", c.name, h, c.want)
		}
	}
	// Agents that are not reviews, or reviews that are idle, do not hold the queue.
	m.agents = []herdr.Agent{{Name: "fix-acme_api-1", Status: "working"}, {Name: "rev-acme_web-1", Status: "idle"}}
	if h := m.queueHold(); h != "" {
		t.Fatalf("fix agents and idle reviews: %q", h)
	}
}

func TestRunQueueStartsOneReviewAtATime(t *testing.T) {
	m, fb := queueModel(t)
	first, second := reviewPR("api", 5, github.StatusToReview), reviewPR("api", 6, github.StatusToReview)
	m.review = []github.PR{first, second}
	m.queue = state.Queue{"acme/gone#1", "acme/api#7", first.Key(), second.Key()}
	m.review = append(m.review, reviewPR("api", 7, github.StatusReviewed))

	cmd := m.runQueue()
	if cmd == nil {
		t.Fatal("the next review starts")
	}
	cmd()
	if len(fb.starts) != 1 || fb.starts[0].agent != "rev-acme_api-5" || !strings.Contains(fb.starts[0].prompt, "Copilot:") {
		t.Fatalf("starts %+v", fb.starts)
	}
	if len(m.queue) != 1 || m.queue[0] != second.Key() || !m.inflight[first.Key()] {
		t.Fatalf("queue %v inflight %v", m.queue, m.inflight)
	}
	// What is saved is the queue after the start, so a restart does not start it again.
	if saved, _ := state.LoadQueue(); len(saved) != 1 || saved[0] != second.Key() {
		t.Fatalf("saved queue %v", saved)
	}
	events := eventTexts(m)
	for _, want := range []string{"acme/gone#1 left the review queue: merged or closed", "api #7 left the review queue: reviewed"} {
		if !strings.Contains(events, want) {
			t.Errorf("events lack %q:\n%s", want, events)
		}
	}
	if m.runQueue() != nil {
		t.Fatal("the next waits while the first is starting")
	}

	// Everything left in the queue is gone: nothing starts and the queue empties.
	m.inflight = map[string]bool{}
	m.queue = state.Queue{"acme/gone#2"}
	if m.runQueue() != nil || len(m.queue) != 0 {
		t.Fatalf("queue %v", m.queue)
	}
	if saved, _ := state.LoadQueue(); len(saved) != 0 {
		t.Fatalf("saved queue %v", saved)
	}
	if m.runQueue() != nil {
		t.Fatal("an empty queue does nothing")
	}
}

func TestRunQueueUsesALiveAgent(t *testing.T) {
	m, fb := queueModel(t)
	again, fresh := reviewPR("api", 5, github.StatusReRequested), reviewPR("api", 6, github.StatusToReview)
	m.review = []github.PR{again, fresh}
	m.byName = map[string]herdr.Agent{"rev-acme_api-5": {Name: "rev-acme_api-5", Status: "idle"}, "rev-acme_api-6": {Name: "rev-acme_api-6", Status: "idle"}}
	m.cfg.Autopilot = true
	m.modes = state.Modes{again.Key(): "autopilot"} // fresh stays on copilot

	m.queue = state.Queue{again.Key()}
	m.runQueue()()
	if len(fb.prompts) != 1 || !strings.Contains(fb.texts[0], "asked for another review") || !strings.Contains(fb.texts[0], "Autopilot:") {
		t.Fatalf("a re-request gets the follow-up: %q", fb.texts)
	}

	m.inflight = map[string]bool{}
	m.queue = state.Queue{fresh.Key()}
	m.runQueue()()
	if len(fb.prompts) != 2 || !strings.HasPrefix(fb.texts[1], "Review the pull request") || !strings.Contains(fb.texts[1], "Copilot:") || len(fb.starts) != 0 {
		t.Fatalf("an idle agent from an earlier session gets the review: %q", fb.texts)
	}

	// A review prompt that fails to render is reported for that PR.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "review-start.md"), []byte("{{.Posting}} {{.Nope}}"), 0o644); err != nil {
		t.Fatal(err)
	}
	ps, err := agents.LoadPrompts(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.prompts = ps
	m.inflight = map[string]bool{}
	m.queue = state.Queue{fresh.Key()}
	msg := m.runQueue()().(dispatchMsg)
	if msg.key != fresh.Key() || msg.err == nil {
		t.Fatalf("msg %+v", msg)
	}
}

func TestQueueKey(t *testing.T) {
	m, _ := fixture(t)
	m.review = append(m.review, reviewPR("api", 6, github.StatusReviewed))
	m = keys(t, m, "2")
	m = keys(t, cursorTo(t, m, isPR(5)), "a")
	if len(m.queue) != 1 || m.queue[0] != "acme/api#5" || m.status != "queued #5 for review (1 in queue)" {
		t.Fatalf("queue %v status %q", m.queue, m.status)
	}
	if m = keys(t, m, "a"); len(m.queue) != 0 || m.status != "took #5 out of the review queue" {
		t.Fatalf("again takes it out: %v %q", m.queue, m.status)
	}
	if m = keys(t, cursorTo(t, m, isPR(6)), "a"); len(m.queue) != 0 || m.status != "#6 is reviewed: nothing for an agent to do" {
		t.Fatalf("not actionable: %v %q", m.queue, m.status)
	}
	m.status = ""
	if m = keys(t, cursorTo(t, m, isHeader("@bob")), "a"); m.status != "" || len(m.queue) != 0 { // Review groups by author
		t.Fatal("a on a header does nothing")
	}
	m = keys(t, m, "1")
	if m = keys(t, cursorTo(t, m, isPR(1)), "a"); m.status != "the queue is for PRs you review; enter starts an agent here" {
		t.Fatalf("your own PR: %q", m.status)
	}
	m = keys(t, m, "3")
	if m = keys(t, cursorTo(t, m, isIssue(3)), "a"); m.status != "the queue is for PRs you review; enter starts an agent here" {
		t.Fatalf("an issue: %q", m.status)
	}
	m.filter = "nothing matches this"
	if m = keys(t, m, "a"); len(m.queue) != 0 {
		t.Fatal("no row, nothing queued")
	}
}

// A watcher on a PR you review sends a re-request to the queue instead of starting an
// agent, once per re-request.
func TestWatcherQueuesReRequests(t *testing.T) {
	m, fb := queueModel(t)
	p := reviewPR("api", 5, github.StatusReRequested)
	m.review = []github.PR{p}
	m.watches[p.Key()] = ""
	runCmds(t, &m)
	if len(fb.starts) != 0 || len(m.queue) != 1 || m.watches[p.Key()] != agents.Baseline(p) {
		t.Fatalf("starts %d queue %v watch %q", len(fb.starts), m.queue, m.watches[p.Key()])
	}
	events := eventTexts(m)
	if !strings.Contains(events, "watcher queued api #5 (1 in queue)") || !strings.Contains(events, "watchers checked 1 PR(s) · 1 sent to the review queue") {
		t.Fatalf("events:\n%s", events)
	}
	// Re-requested again while still queued: it keeps its place.
	m.watches[p.Key()] = ""
	runCmds(t, &m)
	if len(m.queue) != 1 {
		t.Fatalf("queued twice: %v", m.queue)
	}
}

// The queue waits while cutie's agents number agents.max_running, idle ones included:
// finished copilot drafts stay open until you OK them, and must not pile up.
func TestTheQueueWaitsAtTheCap(t *testing.T) {
	m, fb := queueModel(t)
	p := reviewPR("api", 5, github.StatusToReview)
	m.review = []github.PR{p}
	m.queue = state.Queue{p.Key()}
	m.cfg.MaxAgents = 2
	m.byName = map[string]herdr.Agent{
		"fix-acme_api-1": {Name: "fix-acme_api-1", Status: "idle"},
		"rev-acme_web-1": {Name: "rev-acme_web-1", Status: "idle"},
		"my-own-pane":    {Name: "my-own-pane", Status: "working"}, // not cutie's: never counts
	}
	m.agents = []herdr.Agent{m.byName["fix-acme_api-1"], m.byName["rev-acme_web-1"], m.byName["my-own-pane"]}
	if h := m.queueHold(); h != "held: 2 agents open (agents.max_running)" || m.runQueue() != nil {
		t.Fatalf("at the cap: %q", h)
	}
	mustHave(t, "queue lines", lines(m.queueLines(100)), "⧗ Review queue", "held: 2 agents open (agents.max_running)")
	// The cap is a more lasting reason than the settle wait, so it is the one shown.
	m.queueAfter = time.Now().Add(9 * time.Second)
	if h := m.queueHold(); h != "held: 2 agents open (agents.max_running)" {
		t.Fatalf("at the cap while settling: %q", h)
	}
	m.queueAfter = time.Time{}

	m.cfg.MaxAgents = 3
	if h := m.queueHold(); h != "" {
		t.Fatalf("below the cap: %q", h)
	}
	m.cfg.MaxAgents = 0
	if h := m.queueHold(); h != "" {
		t.Fatalf("0 means no cap: %q", h)
	}
	m.cfg.MaxAgents = 1 // enter is never held, so cutie's agents can pass the cap
	if h := m.queueHold(); h != "held: 2 agents open (agents.max_running)" {
		t.Fatalf("above the cap, the count is what is open: %q", h)
	}

	// Closing an agent makes room, and the queue starts its review.
	m.cfg.MaxAgents = 2
	delete(m.byName, "fix-acme_api-1")
	m.agents = m.agents[1:]
	if cmd := m.runQueue(); cmd == nil {
		t.Fatal("room under the cap: the review starts")
	} else {
		cmd()
	}
	if len(fb.starts) != 1 || fb.starts[0].agent != "rev-acme_api-5" {
		t.Fatalf("starts %+v", fb.starts)
	}
}

// At agents.max_running the queue holds only a review that would start a new agent. A
// re-review whose agent is open gets its follow-up, as a watcher's follow-up on your own
// PR does; the other holds still apply to it.
func TestAtTheCapTheQueueStillPromptsAnOpenAgent(t *testing.T) {
	m, fb := queueModel(t)
	again, fresh := reviewPR("api", 5, github.StatusReRequested), reviewPR("api", 6, github.StatusToReview)
	m.review = []github.PR{again, fresh}
	m.cfg.MaxAgents = 2
	m.byName = map[string]herdr.Agent{
		"fix-acme_api-1": {Name: "fix-acme_api-1", Status: "idle"},
		"rev-acme_api-5": {Name: "rev-acme_api-5", Status: "idle"}, // its draft is done
	}
	m.agents = []herdr.Agent{m.byName["fix-acme_api-1"], m.byName["rev-acme_api-5"]}

	// A new agent first in line holds the queue, and the review behind it waits its turn.
	m.queue = state.Queue{fresh.Key(), again.Key()}
	if h := m.queueHold(); h != "held: 2 agents open (agents.max_running)" || m.runQueue() != nil {
		t.Fatalf("a new agent at the cap: %q", h)
	}

	// The other holds apply to an open agent too. PRs that left or need no review are
	// passed over: the queue drops them on its way to the open agent's re-review.
	m.review = append(m.review, reviewPR("api", 7, github.StatusReviewed))
	m.queue = state.Queue{"acme/gone#1", "acme/api#7", again.Key()}
	for _, c := range []struct {
		name string
		set  func(m *model)
		want string
	}{
		{"spending guard", func(m *model) { m.paused = true }, "held by the spending guard"},
		{"settling", func(m *model) { m.queueAfter = time.Now().Add(9 * time.Second) }, "next in"},
		{"a review working", func(m *model) {
			m.agents = []herdr.Agent{{Name: "rev-acme_web-1", Status: "working"}}
		}, "waiting for rev-acme_web-1 (working)"},
	} {
		mm := m
		c.set(&mm)
		if h := mm.queueHold(); !strings.HasPrefix(h, c.want) {
			t.Errorf("%s: %q, want %q", c.name, h, c.want)
		}
	}

	if h := m.queueHold(); h != "" {
		t.Fatalf("an open agent at the cap: %q", h)
	}
	m.runQueue()()
	if !slices.Equal(fb.prompts, []string{"rev-acme_api-5"}) || len(fb.starts) != 0 || len(m.queue) != 0 {
		t.Fatalf("prompts=%v starts=%d queue=%v", fb.prompts, len(fb.starts), m.queue)
	}

	// A queue of PRs that left only drains: there is nothing to hold.
	m.inflight = map[string]bool{}
	m.queue = state.Queue{"acme/gone#2"}
	if h := m.queueHold(); h != "" || m.runQueue() != nil || len(m.queue) != 0 {
		t.Fatalf("hold %q queue %v", h, m.queue)
	}
}

func eventTexts(m model) string {
	var l []string
	for _, e := range m.events {
		l = append(l, e.Text)
	}
	return strings.Join(l, "\n")
}

// Every agent refresh gives the queue a chance to start its next review, and each start
// or prompt makes it wait queueSettle before the next, so the new agent shows as working.
func TestTheQueueRunsOnAgentRefreshesAndSettles(t *testing.T) {
	m, fb := queueModel(t)
	p := reviewPR("api", 5, github.StatusToReview)
	m.review = []github.PR{p}
	m.queue = state.Queue{p.Key()}
	m = feed(t, m, agentsMsg{})
	if len(fb.starts) != 1 || fb.starts[0].agent != "rev-acme_api-5" || len(m.queue) != 0 {
		t.Fatalf("starts %+v queue %v", fb.starts, m.queue)
	}
	if h := m.queueHold(); h != "next in 15s" {
		t.Fatalf("after the start: %q", h)
	}
}

// With several Claude accounts, the guard follows the one with the most room left.
func TestTheGuardFollowsTheRoomiestAccount(t *testing.T) {
	m, _ := fixture(t)
	m, _ = send(m, limitsMsg{limits: []omp.Limit{{Window: "5h", Used: 0.95}, {Window: "5h", Used: 0.30}, {Window: "5h", Used: 0.90}}})
	if l, _ := m.fiveHour(); m.paused || l.Used != 0.30 {
		t.Fatalf("paused %v window %v", m.paused, l.Used)
	}
}

// < and > move the selected queued review one place earlier or later, and save the queue.
func TestAngleBracketsReorderTheQueue(t *testing.T) {
	m, _ := fixture(t)
	m.review = append(m.review, byAuthor(6, "carol", github.StatusToReview), byAuthor(7, "dan", github.StatusToReview))
	m = keys(t, m, "2")
	for _, n := range []int{5, 6, 7} {
		m = keys(t, cursorTo(t, m, isPR(n)), "a")
	}
	m = keys(t, cursorTo(t, m, isPR(6)), "<")
	queueIs(t, m, "acme/api#6 acme/api#5 acme/api#7")
	if m.status != "Review queue reordered" {
		t.Fatalf("status %q", m.status)
	}
	m = keys(t, cursorTo(t, m, isPR(6)), "<") // already first
	queueIs(t, m, "acme/api#6 acme/api#5 acme/api#7")
	m = keys(t, cursorTo(t, m, isPR(6)), ">", ">")
	queueIs(t, m, "acme/api#5 acme/api#7 acme/api#6")
	m = keys(t, cursorTo(t, m, isPR(6)), ">") // already last
	queueIs(t, m, "acme/api#5 acme/api#7 acme/api#6")
}
