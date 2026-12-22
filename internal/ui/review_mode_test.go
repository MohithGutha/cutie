package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/state"
)

func TestModeKey(t *testing.T) {
	m, fb := fixture(t)
	m.cfg.Autopilot = true
	m = keys(t, m, "2")
	m = cursorTo(t, m, isPR(5))
	p := *m.selectedPR()
	if m.modeFor(p) != agents.Copilot {
		t.Fatal("reviews start on copilot")
	}

	m = keys(t, m, "m")
	if m.modeFor(p) != agents.Autopilot || m.status != "#5 → autopilot: its reviewer posts its review with a verdict and opens follow-up issues by itself" {
		t.Fatalf("mode %s status %q", m.modeFor(p), m.status)
	}
	if saved, _ := state.LoadModes(); saved[p.Key()] != "autopilot" {
		t.Fatalf("modes saved: %v", saved)
	}
	if !strings.Contains(eventTexts(m), "api #5 → autopilot") {
		t.Fatal("the switch is logged")
	}
	m.inflight = map[string]bool{}
	m.startCmd(p, "")()
	if len(fb.starts) != 1 || !strings.Contains(fb.starts[0].prompt, "Autopilot: act without waiting for me") {
		t.Fatalf("the start prompt carries the mode: %+v", fb.starts)
	}

	m = keys(t, m, "m")
	if m.modeFor(p) != agents.Copilot || len(m.modes) != 0 || m.status != "#5 → copilot: its reviewer drafts the review and follow-up issues and waits for your OK" {
		t.Fatalf("back to copilot: %v %q", m.modes, m.status)
	}

	// A live review agent is told at once; one waiting on its own question is not.
	m.byName = map[string]herdr.Agent{"rev-acme_api-5": {Name: "rev-acme_api-5", Status: "working"}}
	next, cmd := m.toggleMode()
	if next.status != "telling rev-acme_api-5: autopilot…" || cmd == nil {
		t.Fatalf("status %q", next.status)
	}
	cmd()
	if len(fb.texts) != 1 || fb.texts[0] != agents.ModeChange(agents.Autopilot) {
		t.Fatalf("prompted %q", fb.texts)
	}
	m.byName["rev-acme_api-5"] = herdr.Agent{Name: "rev-acme_api-5", Status: "blocked"}
	next, cmd = next.toggleMode()
	if cmd != nil || !next.statusErr || next.status != "#5 → copilot, but rev-acme_api-5 is waiting for you: answer it in its pane, then press m twice to tell it" {
		t.Fatalf("blocked: %q", next.status)
	}

	m = keys(t, m, "1")
	if m = keys(t, cursorTo(t, m, isPR(1)), "m"); m.status != "review mode is for PRs you review; your own PRs and issues never post" || len(m.modes) != 0 {
		t.Fatalf("your own PR: %q", m.status)
	}
	m = keys(t, m, "3")
	if m = keys(t, cursorTo(t, m, isIssue(3)), "m"); m.status != "review mode is for PRs you review; your own PRs and issues never post" {
		t.Fatalf("an issue: %q", m.status)
	}
}

func TestModesOfClosedPRsAreForgotten(t *testing.T) {
	m, _ := fixture(t)
	m.modes = state.Modes{"acme/api#5": "autopilot", "acme/api#99": "autopilot"}
	m.pruneModes()
	if len(m.modes) != 1 || m.modes["acme/api#5"] != "autopilot" {
		t.Fatalf("modes %v", m.modes)
	}
	if saved, _ := state.LoadModes(); len(saved) != 1 {
		t.Fatalf("saved %v", saved)
	}
	m.modes = state.Modes{"acme/api#5": "autopilot"}
	m.pruneModes() // nothing to forget, nothing written
	if saved, _ := state.LoadModes(); len(saved) != 1 {
		t.Fatalf("saved %v", saved)
	}
	m = feed(t, m, prsMsg{snap: github.Snapshot{Login: "me"}})
	if len(m.modes) != 0 {
		t.Fatal("every refresh forgets closed PRs")
	}
}

func TestReleaseNotice(t *testing.T) {
	m, fb := fixture(t)
	m.cfg.Version = "v0.2.0"
	fb.latest = "v0.3.0"
	if msg := m.fetchRelease()(); msg != (releaseMsg{"v0.3.0"}) {
		t.Fatalf("msg %+v", msg)
	}
	fb.latestErr = errors.New("offline")
	if msg := m.fetchRelease()(); msg != (releaseMsg{""}) {
		t.Fatalf("an error is no tag: %+v", msg)
	}
	next, cmd := m.Update(releaseTickMsg{})
	if cmd == nil || len(drain(cmd)) != 1 { // the fetch; the next tick is a timer
		t.Fatal("a tick fetches the release and ticks again")
	}

	m = next.(model)
	m, _ = send(m, releaseMsg{"v0.1.0"})
	m, _ = send(m, releaseMsg{""})
	if m.latest != "" {
		t.Fatal("an older or missing release is no news")
	}
	m, _ = send(m, releaseMsg{"v0.3.0"})
	if m.latest != "v0.3.0" || !strings.Contains(eventTexts(m), "upstream cutie v0.3.0 is out (this build v0.2.0): merge it into the fork: git fetch upstream && git merge upstream/main") {
		t.Fatalf("latest %q events %s", m.latest, eventTexts(m))
	}
	n := len(m.events)
	if m, _ = send(m, releaseMsg{"v0.3.0"}); len(m.events) != n {
		t.Fatal("the same release is announced once")
	}
	mustHave(t, "header", screen(m), "⬆ upstream v0.3.0 · ? shows how")
	m.help = true
	_, l := m.detail(80)
	mustHave(t, "help", lines(l), "⬆ upstream cutie v0.3.0 is out: merge it into the fork", "git fetch upstream && git merge upstream/main", "queue a review: agents review one PR at a time")
	// A fresh clone of the fork has no upstream remote: both places say how to add it.
	addRemote := "git remote add upstream https://github.com/rohansharmasitoula/cutie"
	mustHave(t, "activity", eventTexts(m), "git merge upstream/main; with no upstream remote yet, first: "+addRemote)
	mustHave(t, "help", lines(l), "  with no upstream remote yet, first:\n  "+addRemote)

	// This build is the fork: installing upstream's release would replace it.
	for _, where := range []string{eventTexts(m), screen(m), lines(l)} {
		if strings.Contains(where, "go install") || strings.Contains(where, "download it") {
			t.Fatalf("an install hint:\n%s", where)
		}
	}
}

// With updates.check off, cutie never asks GitHub for a release and schedules no check.
func TestUpdateCheckOff(t *testing.T) {
	m, fb := fixture(t)
	fb.latest = "v9.0.0"
	m.cfg.Version = "v0.2.0"
	releases := func(m model) (cmds, fetched int) {
		cmds = len(m.Init()().(tea.BatchMsg))
		for _, msg := range drain(m.Init()) {
			if _, ok := msg.(releaseMsg); ok {
				fetched++
			}
		}
		return cmds, fetched
	}
	m.cfg.UpdateCheck = true
	onCmds, onFetched := releases(m)
	m.cfg.UpdateCheck = false
	offCmds, offFetched := releases(m)
	if onFetched != 1 || offFetched != 0 {
		t.Fatalf("release lookups: on %d, off %d", onFetched, offFetched)
	}
	if onCmds-offCmds != 2 {
		t.Fatalf("off drops the lookup and its 12-hourly tick: on %d cmds, off %d", onCmds, offCmds)
	}
}

func TestQueueAndModeViews(t *testing.T) {
	m, _ := fixture(t)
	m.cfg.Autopilot = true
	other := reviewPR("api", 6, github.StatusToReview)
	other.Title = "Second"
	m.review = append(m.review, other)
	m.modes = state.Modes{"acme/api#5": "autopilot"}
	m.queue = state.Queue{"acme/api#5", "acme/api#6", "acme/old#1", "acme/old#2", "acme/old#3", "acme/old#4", "acme/old#5"}
	m.queueAfter = time.Now().Add(time.Minute)
	m.paused = true
	m = keys(t, m, "2")
	m = cursorTo(t, m, isPR(5))

	mustHave(t, "header", screen(m), "✈ 1 on autopilot", "⧗ 7 queued", "⏸ watchers and queue paused",
		"a queue review · A queue first · m copilot/autopilot (per PR)")
	mustHave(t, "row", screen(m), "✈ auto", "⧗ queue 1", "✋ co", "⧗ queue 2")
	_, l := m.detail(120)
	mustHave(t, "detail", lines(l), "⧗ 1 of 7 in the review queue", "Review mode ✈ auto · m switches, also mid-review",
		"posts the review with a verdict and opens follow-up issues by itself")
	m.modes = state.Modes{}
	_, l = m.detail(120)
	mustHave(t, "copilot detail", lines(l), "Review mode ✋ co", "drafts the review, verdict and follow-up issues, then waits for your OK")

	if m.agentsTitle() != "Agents · 0 · ⧗ 7 queued" {
		t.Fatalf("title %q", m.agentsTitle())
	}
	mustHave(t, "agents", lines(m.agentsBody(100)), "⧗ Review queue", "held by the spending guard",
		"1 api #5", "2 api #6 Second", "3 acme/old#1 (not open)", "… 2 more", "no agents running")
	m.agents = []herdr.Agent{{Name: "fix-acme_api-1", Status: "working", Cost: 1, Tokens: -1}}
	mustHave(t, "agents with a queue", lines(m.agentsBody(100)), "⧗ Review queue", "blocked first", "fix-acme_api-1")

	m.paused, m.queueAfter = false, time.Time{}
	mustHave(t, "ready", lines(m.queueLines(100)), "starting the next one")
	m.queue = nil
	if m.queueLines(100) != nil || m.agentsTitle() != "Agents · 1" {
		t.Fatal("no queue, no queue lines")
	}
	mustHave(t, "header without a queue", screen(m), "")
	if strings.Contains(screen(m), "queued") {
		t.Fatal("no queue count without a queue")
	}
}

func TestLinkedPRs(t *testing.T) {
	m, _ := fixture(t)
	known := reviewPR("web", 7, github.StatusToReview)
	known.Title = "Fix the bug"
	m.review = append(m.review, known)
	m.issues[0].Linked = []github.LinkedPR{
		{Repo: "acme/web", Number: 7, State: "OPEN"},
		{Repo: "acme/web", Number: 8, State: "MERGED"},
		{Repo: "acme/api", Number: 9, State: "OPEN", IsDraft: true},
	}
	m = keys(t, m, "3")
	m = cursorTo(t, m, isIssue(3))
	mustHave(t, "issue row", screen(m), "→ #7 #8 api#9")
	_, l := m.detail(120)
	mustHave(t, "issue detail", lines(l), "Linked PRs (3)", "#7 Fix the bug · to review", "#8 merged", "api#9 draft")

	for lp, want := range map[github.LinkedPR]string{
		{Repo: "acme/web", State: "MERGED"}:              string(cGood),
		{Repo: "acme/web", State: "OPEN", IsDraft: true}: string(cDim),
		{Repo: "acme/web", State: "OPEN"}:                string(cCyan),
	} {
		if got := string(linkedColor(lp)); got != want {
			t.Errorf("%+v: colour %s, want %s", lp, got, want)
		}
	}
	m.issues[0].Linked = nil
	if m.linkedLines(m.issues[0]) != nil {
		t.Fatal("no linked PRs, no section")
	}
}

var _ tea.Msg = releaseMsg{}
