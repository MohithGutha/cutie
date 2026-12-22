package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/state"
)

// byAuthor is a PR you review in acme/api, opened by author, in status st.
func byAuthor(n int, author string, st github.Status) github.PR {
	p := reviewPR("api", n, st)
	p.Author = author
	return p
}

func queueIs(t *testing.T, m model, want string) {
	t.Helper()
	if got := strings.Join(m.queue, " "); got != want {
		t.Fatalf("queue %q, want %q", got, want)
	}
	if saved, _ := state.LoadQueue(); strings.Join(saved, " ") != want {
		t.Fatalf("saved queue %v, want %q", saved, want)
	}
}

func frontIs(t *testing.T, m model, keys ...string) {
	t.Helper()
	want := state.QueueFront{}
	for _, k := range keys {
		want[k] = true
	}
	if !reflect.DeepEqual(m.front, want) {
		t.Fatalf("front %v, want %v", m.front, want)
	}
	if saved, _ := state.LoadQueueFront(); !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved front %v, want %v", saved, want)
	}
}

// A reviews.priority person's PR joins the review queue ahead of everyone else's, behind
// the priority PRs already waiting; other PRs join at the end. Names match in any case.
func TestPriorityPeopleJoinTheQueueFirst(t *testing.T) {
	m, _ := fixture(t)
	m.cfg.Priority = []string{"Alice"}
	m.review = append(m.review, byAuthor(6, "alice", github.StatusToReview), byAuthor(7, "carol", github.StatusToReview),
		byAuthor(8, "ALICE", github.StatusReRequested))
	m = keys(t, m, "2")

	m = keys(t, cursorTo(t, m, isPR(5)), "a")
	m = keys(t, cursorTo(t, m, isPR(6)), "a")
	queueIs(t, m, "acme/api#6 acme/api#5")
	if m.status != "queued #6 for review (★ place 1 of 2)" {
		t.Fatalf("status %q", m.status)
	}
	m = keys(t, cursorTo(t, m, isPR(7)), "a")
	queueIs(t, m, "acme/api#6 acme/api#5 acme/api#7")
	if m.status != "queued #7 for review (3 in queue)" {
		t.Fatalf("status %q", m.status)
	}
	m = keys(t, cursorTo(t, m, isPR(8)), "a")
	queueIs(t, m, "acme/api#6 acme/api#8 acme/api#5 acme/api#7")
	if m.status != "queued #8 for review (★ place 2 of 4)" {
		t.Fatalf("status %q", m.status)
	}
}

// A watcher sends a priority person's re-request ahead of the queued PRs of others.
func TestWatchersQueuePriorityReRequestsFirst(t *testing.T) {
	m, _ := queueModel(t)
	m.cfg.Priority = []string{"alice"}
	bob, alice := reviewPR("api", 5, github.StatusToReview), byAuthor(6, "alice", github.StatusReRequested)
	m.review = []github.PR{bob, alice}
	m.queue = state.Queue{bob.Key()}
	m.watches[alice.Key()] = ""
	runCmds(t, &m)
	queueIs(t, m, "acme/api#6 acme/api#5")
	if events := eventTexts(m); !strings.Contains(events, "watcher queued api #6 (★ place 1 of 2)") {
		t.Fatalf("events:\n%s", events)
	}
}

// putFirst puts the selected review first in the queue. The fork bound this to A, which
// upstream now uses for its actions menu.
func putFirst(m model) model { return m.queueFirst() }

// Putting a review first puts it ahead of reviews.priority PRs and of earlier ones put
// first. Priority PRs queued later join behind it, and a takes it out again.
func TestPutFirstPutsAReviewFirst(t *testing.T) {
	m, _ := fixture(t)
	m.cfg.Priority = []string{"alice"}
	m.review = append(m.review, byAuthor(6, "alice", github.StatusToReview), byAuthor(7, "carol", github.StatusToReview),
		byAuthor(8, "alice", github.StatusToReview), reviewPR("api", 10, github.StatusReviewed))
	m.queue = state.Queue{"acme/api#6", "acme/api#5"}
	m = keys(t, m, "2")

	m = putFirst(cursorTo(t, m, isPR(7)))
	queueIs(t, m, "acme/api#7 acme/api#6 acme/api#5")
	frontIs(t, m, "acme/api#7")
	if m.status != "put #7 first in the review queue (3 in queue)" {
		t.Fatalf("status %q", m.status)
	}
	m = keys(t, cursorTo(t, m, isPR(8)), "a")
	queueIs(t, m, "acme/api#7 acme/api#6 acme/api#8 acme/api#5")
	if m.status != "queued #8 for review (★ place 3 of 4)" {
		t.Fatalf("status %q", m.status)
	}
	m = putFirst(cursorTo(t, m, isPR(5)))
	queueIs(t, m, "acme/api#5 acme/api#7 acme/api#6 acme/api#8")
	frontIs(t, m, "acme/api#5", "acme/api#7")

	m = keys(t, cursorTo(t, m, isPR(5)), "a")
	queueIs(t, m, "acme/api#7 acme/api#6 acme/api#8")
	frontIs(t, m, "acme/api#7")
	m = keys(t, cursorTo(t, m, isPR(5)), "a")
	queueIs(t, m, "acme/api#7 acme/api#6 acme/api#8 acme/api#5")
	m = putFirst(cursorTo(t, m, isPR(7)))
	queueIs(t, m, "acme/api#7 acme/api#6 acme/api#8 acme/api#5")
	frontIs(t, m, "acme/api#7")

	m.status = ""
	if m = putFirst(cursorTo(t, m, isPR(10))); m.status != "#10 is reviewed: nothing for an agent to do" || len(m.queue) != 4 {
		t.Fatalf("not actionable: %v %q", m.queue, m.status)
	}
	m.status = ""
	if m = putFirst(cursorTo(t, m, isHeader("@carol"))); m.status != "" || len(m.queue) != 4 {
		t.Fatal("a header is not put first")
	}
	m = keys(t, m, "1")
	if m = putFirst(cursorTo(t, m, isPR(1))); m.status != "the queue is for PRs you review; enter starts an agent here" || len(m.queue) != 4 {
		t.Fatalf("your own PR: %q", m.status)
	}
	m.filter = "nothing matches this"
	if m = putFirst(m); len(m.queue) != 4 {
		t.Fatal("no row, nothing queued")
	}
}

// Starting a review, or finding its PR gone, takes its front mark off with it.
func TestTheFrontMarkLeavesWithThePR(t *testing.T) {
	m, fb := queueModel(t)
	p := byAuthor(5, "carol", github.StatusToReview)
	m.review = []github.PR{p}
	m.queue = state.Queue{"acme/gone#1", p.Key()}
	m.front = state.QueueFront{"acme/gone#1": true, p.Key(): true}
	m.runQueue()()
	if len(fb.starts) != 1 || len(m.queue) != 0 {
		t.Fatalf("starts %+v queue %v", fb.starts, m.queue)
	}
	frontIs(t, m)
}

// Each refresh puts the queue in order for the current reviews.priority, so a list
// changed since the last run applies to PRs already queued, and drops front marks whose
// PR is no longer queued. A queue already in order is not written again.
func TestTheQueueIsReorderedOnRefresh(t *testing.T) {
	m, _ := fixture(t)
	m.cfg.Priority = []string{"alice"}
	review := append(m.review, byAuthor(6, "alice", github.StatusToReview), byAuthor(7, "carol", github.StatusToReview))
	m.queue = state.Queue{"acme/api#5", "acme/gone#1", "acme/api#6", "acme/api#7"}
	m.front = state.QueueFront{"acme/api#7": true}
	m = feed(t, m, prsMsg{snap: github.Snapshot{Login: "me", Mine: m.mine, Review: review}})
	queueIs(t, m, "acme/api#7 acme/api#6 acme/api#5 acme/gone#1")
	frontIs(t, m, "acme/api#7")

	m.front["acme/api#99"] = true
	m = feed(t, m, prsMsg{snap: github.Snapshot{Login: "me", Mine: m.mine, Review: review}})
	frontIs(t, m, "acme/api#7")

	for _, f := range []string{"queue.json", "queue-front.json"} {
		if err := os.Remove(filepath.Join(state.Dir(), f)); err != nil {
			t.Fatal(err)
		}
	}
	m = feed(t, m, prsMsg{snap: github.Snapshot{Login: "me", Mine: m.mine, Review: review}})
	for _, f := range []string{"queue.json", "queue-front.json"} {
		if _, err := os.Stat(filepath.Join(state.Dir(), f)); err == nil {
			t.Errorf("%s written again with nothing changed", f)
		}
	}
}

// In the Review tab a reviews.priority person's PRs list first within each status and
// are marked ★. A PR that needs you stays above one that doesn't, and the updated and
// waiting sorts ignore priority.
func TestPriorityPeopleListFirstInTheReviewTab(t *testing.T) {
	m, _ := fixture(t)
	m.cfg.Priority = []string{"alice", "me"}
	bob := reviewPR("api", 6, github.StatusToReview)
	bob.UpdatedAt = t0.Add(2 * time.Hour)
	alice := byAuthor(7, "alice", github.StatusToReview)
	alice.UpdatedAt = t0
	reRequested := reviewPR("api", 8, github.StatusReRequested)
	reRequested.UpdatedAt = t0.Add(time.Hour)
	order := func() string {
		prs := []github.PR{bob, alice, reRequested}
		m.sortPRs(prs)
		var ns []string
		for _, p := range prs {
			ns = append(ns, p.Key())
		}
		return strings.Join(ns, " ")
	}
	if got := order(); got != "acme/api#8 acme/api#7 acme/api#6" {
		t.Fatalf("by status: %s", got)
	}
	m.sort = sortUpdated
	if got := order(); got != "acme/api#6 acme/api#8 acme/api#7" {
		t.Fatalf("by update: %s", got)
	}
	m.sort = sortUrgent

	m.review = []github.PR{bob, alice}
	m = keys(t, m, "2")
	mustHave(t, "headers", screen(m), "★ @alice", "▾ @bob") // grouped by author, the header names them
	if strings.Contains(screen(m), "★ @bob") {
		t.Fatal("bob is not a priority person")
	}
	m.byUser = false // by repo, each row names its author
	mustHave(t, "rows", screen(m), "★ @alice", "  @bob")
	if strings.Contains(screen(m), "★ @bob") {
		t.Fatal("bob is not a priority person")
	}
	m.tab = tabLinear // a Linear team or ClickUp list named like a priority person is not them
	if h := m.renderHeader(item{header: true, repo: "alice", label: "alice", count: 1}, 40); strings.Contains(h, "★") {
		t.Fatalf("task group starred: %q", h)
	}
	m.tab = tabReview
	m = cursorTo(t, m, isPR(6))
	_, l := m.detail(120)
	if strings.Contains(lines(l), "★") {
		t.Fatalf("bob's detail:\n%s", lines(l))
	}
	m = cursorTo(t, m, isPR(7))
	_, l = m.detail(120)
	mustHave(t, "alice's detail", lines(l), "★ @alice")

	m = keys(t, m, "1")
	m = cursorTo(t, m, isPR(1))
	if _, l = m.detail(120); strings.Contains(lines(l), "★") {
		t.Fatalf("your own PR is never a priority review:\n%s", lines(l))
	}
}

// The queue panel marks PRs put first (↑) and priority people's PRs (★).
func TestQueueMarks(t *testing.T) {
	m, _ := fixture(t)
	m.cfg.Priority = []string{"alice"}
	m.review = append(m.review, byAuthor(6, "alice", github.StatusToReview), byAuthor(7, "carol", github.StatusToReview))
	m.queue = state.Queue{"acme/api#7", "acme/api#6", "acme/api#5"}
	m.front = state.QueueFront{"acme/api#7": true}
	mustHave(t, "queue", lines(m.queueLines(100)), "1 ↑ api #7", "2 ★ api #6", "3 api #5")
}
