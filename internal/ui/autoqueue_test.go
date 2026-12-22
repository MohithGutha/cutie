package ui

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/state"
)

// refresh feeds a PR list for login "me" whose review requests are review, keeping your
// PRs and issues.
func refresh(t *testing.T, m model, review ...github.PR) model {
	t.Helper()
	return refreshAs(t, m, "me", review...)
}

func refreshAs(t *testing.T, m model, login string, review ...github.PR) model {
	t.Helper()
	return feed(t, m, prsMsg{snap: github.Snapshot{Login: login, Mine: m.mine, Review: review, Issues: m.issues}})
}

// req is a PR you review in acme/api by author, with GitHub asking you ("me") by name.
func req(n int, author string, st github.Status) github.PR {
	p := byAuthor(n, author, st)
	p.Reviewers = append(p.Reviewers, github.Reviewer{Login: "me", State: "REQUESTED"})
	return p
}

// seenIs checks which review requests cutie holds as listed, in memory and on disk.
func seenIs(t *testing.T, m model, keys ...string) {
	t.Helper()
	got := slices.Sorted(maps.Keys(m.seen.Reviews))
	slices.Sort(keys)
	if m.seen.Reviews == nil || !slices.Equal(got, keys) {
		t.Fatalf("seen %v, want %v", got, keys)
	}
	saved, _ := state.LoadSeenReviews()
	if s := slices.Sorted(maps.Keys(saved.Reviews)); saved.Reviews == nil || !slices.Equal(s, keys) || saved.Login != m.seen.Login || saved.Scope != m.seen.Scope {
		t.Fatalf("saved %+v, want %v", saved, keys)
	}
}

func autoQueueModel(t *testing.T) model {
	t.Helper()
	m, _ := fixture(t)
	m.cfg.AutoQueue, m.cfg.Priority = true, []string{"alice"}
	return m
}

// The first list cutie ever gets is only recorded: requests already waiting stay as
// they are, so a backlog does not start a burst of agents.
func TestTheFirstReviewListIsOnlyRecorded(t *testing.T) {
	m := autoQueueModel(t)
	if m.seen.Reviews != nil {
		t.Fatalf("a fresh install has listed nothing: %v", m.seen)
	}
	m = refresh(t, m, req(6, "alice", github.StatusToReview))
	queueIs(t, m, "")
	seenIs(t, m, "acme/api#6")
	if m.seen.Login != "me" || len(m.watches) != 0 {
		t.Fatalf("login %q watches %v", m.seen.Login, m.watches)
	}
}

// With nothing waiting the first time, the empty list is still recorded, so the next
// request counts as new.
func TestAnEmptyFirstListStillCounts(t *testing.T) {
	m := autoQueueModel(t)
	m = refresh(t, m)
	seenIs(t, m)
	m = refresh(t, m, req(9, "alice", github.StatusToReview))
	queueIs(t, m, "acme/api#9")
}

// A new request naming you from a reviews.priority person joins the queue ahead of
// others' PRs and is watched. Others' requests, team requests, reviewed PRs and requests
// already listed are not queued.
func TestNewRequestsFromPriorityPeopleJoinTheQueue(t *testing.T) {
	m := autoQueueModel(t)
	waiting := req(6, "alice", github.StatusToReview)
	m = refresh(t, m, waiting)

	bob, reviewed, fresh := req(7, "bob", github.StatusToReview), req(8, "alice", github.StatusReviewed), req(9, "Alice", github.StatusToReview)
	carol, team := req(11, "carol", github.StatusToReview), byAuthor(12, "alice", github.StatusReRequested)
	team.Reviewers = []github.Reviewer{{Login: "me", State: "COMMENTED"}, {Login: "backend", State: "REQUESTED"}} // your team, not you
	m.queue = state.Queue{bob.Key()}                                                                              // queued with a before alice asked
	m.watches[fresh.Key()] = "old"
	m = refresh(t, m, waiting, bob, reviewed, fresh, carol, team)
	queueIs(t, m, "acme/api#9 acme/api#7")
	seenIs(t, m, "acme/api#6", "acme/api#7", "acme/api#8", "acme/api#9", "acme/api#11", "acme/api#12")
	saved, _ := state.LoadWatches()
	if !maps.Equal(m.watches, state.Watches{fresh.Key(): ""}) || !maps.Equal(saved, m.watches) {
		t.Fatalf("only the new request is watched, from this request: %v saved %v", m.watches, saved)
	}
	mustHave(t, "activity", eventTexts(m), "auto-queued api #9 from @Alice (★ place 1 of 2)")

	// Listed again, nothing is new.
	m = refresh(t, m, waiting, bob, reviewed, fresh, carol, team)
	queueIs(t, m, "acme/api#9 acme/api#7")
	if n := strings.Count(eventTexts(m), "auto-queued"); n != 1 {
		t.Fatalf("auto-queued %d times", n)
	}
}

// A re-request from a priority person is a new request, whether or not the PR is
// watched, and each later re-request is another one.
func TestAReRequestIsANewRequest(t *testing.T) {
	m := autoQueueModel(t)
	done := req(6, "alice", github.StatusReviewed)
	m = refresh(t, m, done)
	queueIs(t, m, "")

	again := done
	again.Status = github.StatusReRequested
	m = refresh(t, m, again)
	queueIs(t, m, "acme/api#6")
	if b := m.watches[again.Key()]; b != t0.Format(time.RFC3339) {
		t.Fatalf("watched from this re-request: %q", b)
	}
	m = keys(t, cursorTo(t, keys(t, m, "2"), isPR(6)), "a")
	m = refresh(t, m, again)
	queueIs(t, m, "")

	later := again
	later.MyLastReview = t0.Add(time.Hour) // you reviewed again, and alice asked again
	m = refresh(t, m, later)
	queueIs(t, m, "acme/api#6")
}

// Off by default: new requests are recorded but not queued, so turning it on later does
// not queue what arrived while it was off.
func TestAutoQueueIsOffByDefault(t *testing.T) {
	m := autoQueueModel(t)
	m.cfg.AutoQueue = false
	m = refresh(t, m)
	fresh := req(9, "alice", github.StatusToReview)
	m = refresh(t, m, fresh)
	queueIs(t, m, "")
	seenIs(t, m, "acme/api#9")
	if len(m.watches) != 0 {
		t.Fatalf("nothing watched: %v", m.watches)
	}
	m.cfg.AutoQueue = true
	m = refresh(t, m, fresh)
	queueIs(t, m, "")
}

// a takes an auto-queued PR out until its author asks again, even when the PR drops out
// of one list while the watchers run (they drop its watch) and then comes back.
func TestTakingOutAnAutoQueuedPRKeepsItOutUntilAskedAgain(t *testing.T) {
	m := autoQueueModel(t)
	m = refresh(t, m)
	fresh := req(9, "alice", github.StatusToReview)
	m = refresh(t, m, fresh)
	m = keys(t, cursorTo(t, keys(t, m, "2"), isPR(9)), "a")
	queueIs(t, m, "")

	m.agents = []herdr.Agent{} // so the watchers run with the next list
	m = refresh(t, m)
	if _, ok := m.watches[fresh.Key()]; ok || m.seen.Reviews[fresh.Key()].Missing.IsZero() {
		t.Fatalf("missing once: watches %v seen %+v", m.watches, m.seen.Reviews)
	}
	m = refresh(t, m, fresh)
	queueIs(t, m, "")
	if !m.seen.Reviews[fresh.Key()].Missing.IsZero() {
		t.Fatalf("listed again: %+v", m.seen.Reviews[fresh.Key()])
	}

	again := fresh
	again.Status = github.StatusReRequested
	m = refresh(t, m, again)
	queueIs(t, m, "acme/api#9")
}

// A request already in the queue is not added twice.
func TestAQueuedRequestIsNotAddedTwice(t *testing.T) {
	m := autoQueueModel(t)
	m = refresh(t, m)
	queued := req(9, "alice", github.StatusToReview)
	m.queue = state.Queue{queued.Key()}
	if err := m.queue.Save(); err != nil {
		t.Fatal(err)
	}
	m = refresh(t, m, queued)
	queueIs(t, m, "acme/api#9")
	if strings.Contains(eventTexts(m), "auto-queued") || len(m.watches) != 0 {
		t.Fatalf("left alone: %s %v", eventTexts(m), m.watches)
	}
}

// A request that leaves the list is forgotten a week later, not at once.
func TestARequestIsForgottenAWeekAfterItLeaves(t *testing.T) {
	m := autoQueueModel(t)
	a, b := req(6, "bob", github.StatusToReview), req(7, "bob", github.StatusToReview)
	m = refresh(t, m, a, b)
	m = refresh(t, m, b)
	seenIs(t, m, "acme/api#6", "acme/api#7")
	gone := m.seen.Reviews[a.Key()]
	gone.Missing = time.Now().Add(-6 * 24 * time.Hour)
	m.seen.Reviews[a.Key()] = gone
	m = refresh(t, m, b)
	seenIs(t, m, "acme/api#6", "acme/api#7")
	gone.Missing = time.Now().Add(-8 * 24 * time.Hour)
	m.seen.Reviews[a.Key()] = gone
	m = refresh(t, m, b)
	seenIs(t, m, "acme/api#7")
}

// Another account or other owner and repo filters list other requests, so their first
// list is only recorded, like the first list ever.
func TestAnotherAccountOrScopeIsAFirstList(t *testing.T) {
	m := autoQueueModel(t)
	m = refresh(t, m, req(6, "alice", github.StatusToReview))

	m.cfg.Owners = []string{"acme"}
	m = refresh(t, m, req(6, "alice", github.StatusToReview), req(7, "alice", github.StatusToReview))
	queueIs(t, m, "")
	if m.seen.Scope != "user:acme" {
		t.Fatalf("scope %q", m.seen.Scope)
	}

	backlog := req(8, "alice", github.StatusToReview)
	backlog.Reviewers = []github.Reviewer{{Login: "you", State: "REQUESTED"}}
	m = refreshAs(t, m, "you", backlog)
	queueIs(t, m, "")
	seenIs(t, m, "acme/api#8")
	if m.seen.Login != "you" {
		t.Fatalf("login %q", m.seen.Login)
	}
}

// A re-request stays handled when one list shows the PR as reviewed (the requested
// search missed it, or your review fell out of the reviews GitHub returns), so a
// taken out PR does not come back and an idle agent is not asked twice.
func TestAReRequestListedAsReviewedForAWhileIsNotNewAgain(t *testing.T) {
	for _, between := range []github.Status{github.StatusReviewed, github.StatusToReview} {
		t.Run(between.Label(), func(t *testing.T) {
			m := autoQueueModel(t)
			done := req(6, "alice", github.StatusReviewed)
			m = refresh(t, m, done)
			again := done
			again.Status = github.StatusReRequested
			m = refresh(t, m, again)
			m = keys(t, cursorTo(t, keys(t, m, "2"), isPR(6)), "a")
			queueIs(t, m, "")

			blip := again
			blip.Status = between
			m = refresh(t, m, blip)
			if got := m.seen.Reviews[again.Key()].Request; got != t0.Format(time.RFC3339) {
				t.Fatalf("held request %q", got)
			}
			m = refresh(t, m, again)
			queueIs(t, m, "")
			if n := strings.Count(eventTexts(m), "auto-queued"); n != 1 {
				t.Fatalf("auto-queued %d times", n)
			}
		})
	}
}

// enter on a queued PR starts its agent and takes it out of the queue, so the queue
// does not hand the agent the start prompt again once it is idle.
func TestEnterOnAQueuedPRTakesItOut(t *testing.T) {
	m := autoQueueModel(t)
	fb := m.be.(*fakeBackend)
	m = refresh(t, m)
	busy := []herdr.Agent{{Name: "rev-acme_api-5", Status: "working", PaneID: "p5"}}
	m = feed(t, m, agentsMsg{agents: busy})
	m = refresh(t, m, req(7, "bob", github.StatusToReview), req(8, "carol", github.StatusToReview), req(9, "alice", github.StatusToReview))
	m = keys(t, cursorTo(t, keys(t, m, "2"), isPR(7)), "a")
	m = keys(t, cursorTo(t, keys(t, m, "2"), isPR(9)), "A") // put first too, so it has a front mark
	m = keys(t, cursorTo(t, keys(t, m, "2"), isPR(8)), "A")
	queueIs(t, m, "acme/api#8 acme/api#9 acme/api#7")
	frontIs(t, m, "acme/api#8", "acme/api#9")
	m = keys(t, cursorTo(t, keys(t, m, "2"), isPR(9)), "enter")
	queueIs(t, m, "acme/api#8 acme/api#7")
	frontIs(t, m, "acme/api#8")
	if len(fb.starts) != 1 {
		t.Fatalf("starts %d", len(fb.starts))
	}
	m.queueAfter = time.Time{}
	both := []herdr.Agent{{Name: "rev-acme_api-5", Status: "idle", PaneID: "p5"}, {Name: "rev-acme_api-9", Status: "idle", PaneID: "p9"}}
	m = feed(t, m, agentsMsg{agents: both})
	if len(fb.prompts) != 0 {
		t.Fatalf("prompted again: %v", fb.prompts)
	}
}
