package ui

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/omp"
	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/testutil"
	"github.com/rohansharmasitoula/cutie/internal/usage"
)

// ---- driver ----

// drain runs cmd and returns the messages it produces. Batches are opened. A command
// still running after a short wait is a timer (poll tick, cursor blink) and is skipped.
func drain(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	select {
	case msg := <-ch:
		if batch, ok := msg.(tea.BatchMsg); ok {
			var out []tea.Msg
			for _, c := range batch {
				out = append(out, drain(c)...)
			}
			return out
		}
		if msg == nil {
			return nil
		}
		return []tea.Msg{msg}
	case <-time.After(100 * time.Millisecond):
		return nil
	}
}

// send runs msg through Update and returns the new model and its commands' messages.
func send(m model, msg tea.Msg) (model, []tea.Msg) {
	next, cmd := m.Update(msg)
	return next.(model), drain(cmd)
}

// feed sends msg, then every message its commands produce, until none are left.
func feed(t *testing.T, m model, msg tea.Msg) model {
	t.Helper()
	queue := []tea.Msg{msg}
	for i := 0; len(queue) > 0; i++ {
		if i > 50 {
			t.Fatal("messages never settle")
		}
		var out []tea.Msg
		m, out = send(m, queue[0])
		queue = append(queue[1:], out...)
	}
	return m
}

func key(s string) tea.KeyMsg {
	named := map[string]tea.KeyType{"enter": tea.KeyEnter, "esc": tea.KeyEsc, "up": tea.KeyUp, "down": tea.KeyDown,
		"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd, "tab": tea.KeyTab,
		"shift+tab": tea.KeyShiftTab, "ctrl+c": tea.KeyCtrlC, " ": tea.KeySpace}
	if k, ok := named[s]; ok {
		return tea.KeyMsg{Type: k}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func keys(t *testing.T, m model, ks ...string) model {
	t.Helper()
	for _, k := range ks {
		m = feed(t, m, key(k))
	}
	return m
}

func has(msgs []tea.Msg, match func(tea.Msg) bool) bool {
	for _, msg := range msgs {
		if match(msg) {
			return true
		}
	}
	return false
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for range 100 {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition never became true")
}

// ---- fixture ----

func isPR(n int) func(item) bool {
	return func(it item) bool { return it.pr != nil && it.pr.Number == n }
}
func isIssue(n int) func(item) bool {
	return func(it item) bool { return it.issue != nil && it.issue.Number == n }
}
func isHeader(r string) func(item) bool {
	return func(it item) bool { return it.header && it.repo == r }
}

func cursorTo(t *testing.T, m model, match func(item) bool) model {
	t.Helper()
	for i, it := range m.items() {
		if match(it) {
			m.cursor = i
			return m
		}
	}
	t.Fatal("no such row")
	return m
}

// fixture is a wide dashboard: your PR #1 needs work, your #2 is in review, bob's #5
// waits for your review, and issue #3 is assigned to you.
func fixture(t *testing.T) (model, *fakeBackend) {
	t.Helper()
	root := t.TempDir()
	gitClone(t, root, "api")
	gitClone(t, root, "web")
	m, fb := newTestModel(t, config.Config{Folders: []config.Folder{{Path: root, StartIn: config.StartInClone}}, AgentKind: "claude", HasOmp: true, Limits: config.LimitsOmp, Spend: config.SpendOmp, Guard: 0.85, WatchGap: 30 * time.Minute, Interval: time.Minute})
	inReview := minePR("api", 2)
	inReview.Status, inReview.LastFeedback = github.StatusInReview, time.Time{}
	m.mine = []github.PR{minePR("api", 1), inReview}
	m.review = []github.PR{{Repo: "acme/api", RepoName: "api", Number: 5, Author: "bob", Status: github.StatusToReview,
		URL: "https://github.com/acme/api/pull/5", HeadOID: "h1", Branch: "b5", Base: "main"}}
	m.issues = []github.Issue{{Repo: "acme/web", RepoName: "web", Number: 3, Title: "Bug", URL: "https://github.com/acme/web/issues/3",
		Labels: []string{"bug"}, Comments: 2, Author: "ann", UpdatedAt: t0}}
	m.width, m.height, m.loading, m.refreshed = 180, 46, false, time.Now()
	return m, fb
}

// ---- data messages ----

func TestWindowSize(t *testing.T) {
	m, _ := fixture(t)
	m, _ = send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.width != 100 || m.height != 30 {
		t.Fatalf("size %dx%d", m.width, m.height)
	}
}

func TestSnapshots(t *testing.T) {
	m, fb := fixture(t)
	m.refreshed, m.mine, m.review, m.issues = time.Time{}, nil, nil, nil
	p := minePR("api", 1)
	p.CI = "PENDING"
	m = feed(t, m, prsMsg{snap: github.Snapshot{Login: "me", Mine: []github.PR{p}, Rate: github.RateLimit{Remaining: 9, Limit: 10}}})
	if m.login != "me" || len(m.mine) != 1 || len(m.events) != 0 || m.refreshed.IsZero() || m.rate.Remaining != 9 {
		t.Fatalf("first snapshot: login %q mine %d events %d", m.login, len(m.mine), len(m.events))
	}

	p.CI = "FAILURE"
	m = feed(t, m, prsMsg{snap: github.Snapshot{Login: "me", Mine: []github.PR{p}}})
	if len(m.events) != 1 || m.events[0].Text != "CI failed on api #1" {
		t.Fatalf("later snapshots report changes: %+v", m.events)
	}

	// With agents known and the watch gap passed, watchers run on the new snapshot.
	m.agents, m.watchedAt = []herdr.Agent{}, time.Time{}
	m.watches[p.Key()] = ""
	m = feed(t, m, prsMsg{snap: github.Snapshot{Login: "me", Mine: []github.PR{p}}})
	if len(fb.starts) != 1 || m.watchedAt.IsZero() {
		t.Fatalf("watchers did not run: starts %d", len(fb.starts))
	}
}

func TestSnapshotErrors(t *testing.T) {
	m, _ := fixture(t)
	m, out := send(m, prsMsg{err: errors.New("boom")})
	if m.status != "boom" || !m.statusErr || len(out) != 0 {
		t.Fatalf("status %q out %v", m.status, out)
	}

	bin := testutil.BinDir(t)
	gh := testutil.NewFake(t, bin, "gh", testutil.Rule{Match: "rate_limit", Stdout: `{"resources":{"graphql":{"limit":5000,"remaining":0,"reset":1798000000}}}`})
	// The lookup spawns gh, so its command is run to completion rather than drained.
	next, cmd := m.Update(prsMsg{err: errors.New("GitHub: API rate limit exceeded")})
	m = next.(model)
	rate, ok := cmd().(rateMsg)
	if !ok {
		t.Fatal("a rate-limit error should look up the reset time")
	}
	m = feed(t, m, rate)
	if m.rate.Remaining != 0 || !strings.Contains(m.status, "polling resumes at") {
		t.Fatalf("rate %+v status %q", m.rate, m.status)
	}

	gh.SetRules(testutil.Rule{Match: "rate_limit", Exit: 1})
	if _, cmd = m.Update(prsMsg{err: errors.New("rate limit")}); cmd() != nil {
		t.Fatal("a failed lookup sends nothing")
	}
}

func TestAgentMessages(t *testing.T) {
	m, fb := fixture(t)
	m.agents = nil
	m, _ = send(m, agentsMsg{err: errors.New("herdr down")})
	if m.status != "herdr down" || m.agentBusy {
		t.Fatalf("status %q", m.status)
	}

	m = cursorTo(t, m, isPR(1))
	fb.tail = []string{"editing a.go"}
	m = feed(t, m, agentsMsg{agents: []herdr.Agent{{Name: "fix-acme_api-1", Status: "working", PaneID: "p1"}, {PaneID: "p2", Status: "idle"}}})
	if len(m.byName) != 1 || m.tailFor != "fix-acme_api-1" || m.tail[0] != "editing a.go" || len(m.events) != 0 {
		t.Fatalf("byName %v tail %q for %q", m.byName, m.tail, m.tailFor)
	}

	m = feed(t, m, agentsMsg{agents: []herdr.Agent{{Name: "fix-acme_api-1", Status: "blocked", PaneID: "p1"}}})
	if len(fb.notified) != 1 || fb.notified[0] != "cutie: agent needs you" || m.events[0].Text != "fix-acme_api-1 is waiting for you" {
		t.Fatalf("notified %q events %+v", fb.notified, m.events)
	}

	fb.tailErr = errors.New("pane gone")
	m = feed(t, m, agentsMsg{agents: []herdr.Agent{{Name: "fix-acme_api-1", Status: "blocked", PaneID: "p1"}}})
	if m.tail[0] != "pane gone" {
		t.Fatalf("a tail error is shown as the tail: %q", m.tail)
	}

	m = feed(t, m, agentsMsg{agents: []herdr.Agent{}})
	if m.tailFor != "" || m.tail != nil {
		t.Fatal("the tail of a gone agent is cleared")
	}
}

func TestLimitsPauseAndResumeWatchers(t *testing.T) {
	m, _ := fixture(t)
	m, _ = send(m, limitsMsg{err: errors.New("omp failed")})
	if m.status != "omp failed" {
		t.Fatal(m.status)
	}
	m, _ = send(m, limitsMsg{limits: []omp.Limit{{Window: "7d", Used: 0.99}}})
	if m.paused {
		t.Fatal("only the 5h window pauses watchers")
	}
	m, _ = send(m, limitsMsg{limits: []omp.Limit{{Window: "5h", Used: 0.9}}})
	if !m.paused || m.events[0].Text != "watchers paused: 5h window at 90%" {
		t.Fatalf("paused %v events %+v", m.paused, m.events)
	}
	m, _ = send(m, limitsMsg{limits: []omp.Limit{{Window: "5h", Used: 0.95}}})
	if len(m.events) != 1 {
		t.Fatal("staying paused is not news")
	}
	m, _ = send(m, limitsMsg{limits: []omp.Limit{{Window: "5h", Used: 0.5}}})
	if m.paused || m.events[0].Text != "watchers resumed" {
		t.Fatalf("paused %v events %+v", m.paused, m.events)
	}
}

func TestStats(t *testing.T) {
	m, _ := fixture(t)
	m, _ = send(m, statsMsg{err: errors.New("no stats")})
	if m.status != "no stats" || m.stats != nil {
		t.Fatal(m.status)
	}
	m, _ = send(m, statsMsg{stats: usage.Stats{Cost: 3}})
	if m.stats == nil || m.stats.Cost != 3 {
		t.Fatal("stats not kept")
	}
}

func TestTicks(t *testing.T) {
	m, fb := fixture(t)
	fb.snap = github.Snapshot{Login: "tick"}

	m.loading = true
	if m, out := send(m, ghTickMsg{}); len(out) != 0 || !m.loading {
		t.Fatal("no second poll while one runs")
	}
	m.loading = false
	m.rate = github.RateLimit{Limit: 5000, Remaining: 100, ResetAt: time.Now().Add(time.Hour)}
	m, out := send(m, ghTickMsg{})
	if len(out) != 0 || !strings.Contains(m.status, "GitHub budget low (100 left)") {
		t.Fatalf("low budget: out %v status %q", out, m.status)
	}
	m.rate = github.RateLimit{}
	m, out = send(m, ghTickMsg{})
	if !m.loading || !has(out, func(msg tea.Msg) bool { p, ok := msg.(prsMsg); return ok && p.snap.Login == "tick" }) {
		t.Fatalf("poll: %v", out)
	}

	m.agentBusy = true
	if _, out = send(m, agentTickMsg{}); len(out) != 0 {
		t.Fatal("no second agent poll while one runs")
	}
	m.agentBusy = false
	m, out = send(m, agentTickMsg{})
	if !m.agentBusy || !has(out, func(msg tea.Msg) bool { _, ok := msg.(agentsMsg); return ok }) {
		t.Fatalf("agent poll: %v", out)
	}

	if _, out = send(m, limitTickMsg{}); !has(out, func(msg tea.Msg) bool { _, ok := msg.(limitsMsg); return ok }) {
		t.Fatal("limit poll")
	}
	if _, out = send(m, statsTickMsg{}); !has(out, func(msg tea.Msg) bool { _, ok := msg.(statsMsg); return ok }) {
		t.Fatal("stats poll")
	}
	m.cfg.HasOmp = false
	if _, out = send(m, limitTickMsg{}); len(out) != 0 {
		t.Fatal("no omp, no limit poll")
	}
	if _, out = send(m, statsTickMsg{}); len(out) != 0 {
		t.Fatal("no omp, no stats poll")
	}
}

func TestDispatchResults(t *testing.T) {
	m, _ := fixture(t)
	m.inflight["k"] = true
	m, _ = send(m, dispatchMsg{key: "k", note: "started x"})
	if m.inflight["k"] || m.status != "started x" || m.events[0].Text != "started x" {
		t.Fatalf("ok: %+v", m)
	}
	m, _ = send(m, dispatchMsg{key: "k", err: errors.New("no pane")})
	if m.status != "no pane" || !m.statusErr {
		t.Fatal("error not shown")
	}
}

// ---- mouse ----

func click(x, y int) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
}

func rowY(m model, i int) int { return headerH + 2 + i - m.offset }

func TestMouseIsIgnoredWhileTyping(t *testing.T) {
	m, _ := fixture(t)
	m.mode = inputFilter
	m, _ = send(m, tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if m.cursor != 0 {
		t.Fatal("cursor moved while typing")
	}
}

func TestWheelAndClicks(t *testing.T) {
	m, fb := fixture(t)
	m, _ = send(m, tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	m, _ = send(m, tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	m, _ = send(m, tea.MouseMsg{Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress})
	if m.cursor != 1 {
		t.Fatalf("cursor %d", m.cursor)
	}

	m = keys(t, m, "home")
	row := cursorTo(t, m, isPR(1)).cursor
	m, _ = send(m, click(2, rowY(m, row)))
	if m.cursor != row || len(fb.starts) != 0 {
		t.Fatal("the first click selects")
	}
	m = feed(t, m, click(2, rowY(m, row)))
	if len(fb.starts) != 1 || fb.starts[0].agent != "fix-acme_api-1" {
		t.Fatalf("a click on the selected row starts its agent: %+v", fb.starts)
	}

	before := m.cursor
	for _, c := range []tea.MouseMsg{click(m.leftW()+5, rowY(m, 0)), click(2, 0), click(2, rowY(m, len(m.items())+1))} {
		if m, _ = send(m, c); m.cursor != before {
			t.Fatalf("a click outside the rows moved the cursor: %+v", c)
		}
	}
}

func TestDragEveryBorder(t *testing.T) {
	m, _ := fixture(t)
	mainTop, mainEnd := headerH, headerH+m.mainH()
	cases := []struct {
		b        border
		x, y     int
		toX, toY int
		moved    func(state.Sizes) bool
	}{
		{borderList, m.leftW(), mainTop + 3, 90, mainTop + 3, func(s state.Sizes) bool { return s.List == 0.5 }},
		{borderDetail, m.leftW() + 5, mainTop + m.detailH(), m.leftW() + 5, mainTop + 10, func(s state.Sizes) bool { return s.Detail != state.DefaultSizes().Detail }},
		{borderAgents, m.leftW() + m.agentsW(), mainTop + m.detailH() + 2, m.leftW() + 20, mainTop + m.detailH() + 2, func(s state.Sizes) bool { return s.Agents != state.DefaultSizes().Agents }},
		{borderActivity, 10, mainEnd, 10, mainEnd - 4, func(s state.Sizes) bool { return s.Activity > 0 }},
	}
	for _, c := range cases {
		m.sizes = state.DefaultSizes()
		m, _ = send(m, click(c.x, c.y))
		if m.drag != c.b || m.status != "resizing: drag, then release" {
			t.Fatalf("press at %d,%d: drag %d, want %d", c.x, c.y, m.drag, c.b)
		}
		m, _ = send(m, tea.MouseMsg{X: c.toX, Y: c.toY, Action: tea.MouseActionMotion})
		m, _ = send(m, tea.MouseMsg{X: c.toX, Y: c.toY, Action: tea.MouseActionRelease})
		if m.drag != borderNone || !c.moved(m.sizes) || m.status != "layout saved · = resets it" {
			t.Fatalf("border %d: sizes %+v status %q", c.b, m.sizes, m.status)
		}
	}
	if saved, _ := state.LoadSizes(); saved.Activity == 0 {
		t.Fatal("sizes.json not written")
	}
	if b := m.borderAt(m.leftW()+30, mainTop+1); b != borderNone {
		t.Fatalf("inside a panel there is no border: %d", b)
	}
	m.width = 100
	if b := m.borderAt(m.leftW(), mainTop+3); b != borderNone {
		t.Fatal("a narrow screen has no column borders")
	}
	m.drag = borderNone
	m.dragTo(5, 5) // nothing dragged: nothing moves
}

// ---- keys ----

func TestQuit(t *testing.T) {
	for _, k := range []string{"q", "ctrl+c"} {
		m, _ := fixture(t)
		if _, out := send(m, key(k)); !has(out, func(msg tea.Msg) bool { _, ok := msg.(tea.QuitMsg); return ok }) {
			t.Fatalf("%s should quit", k)
		}
	}
}

func TestMovementKeys(t *testing.T) {
	m, _ := fixture(t)
	n := len(m.items())
	steps := []struct {
		k      string
		cursor int
		tab    int
	}{
		{"down", 1, tabMine}, {"j", 2, tabMine}, {"up", 1, tabMine}, {"k", 0, tabMine},
		{"end", n - 1, tabMine}, {"home", 0, tabMine}, {"pgdown", n - 1, tabMine}, {"pgup", 0, tabMine},
		{"tab", 0, tabReview}, {"shift+tab", 0, tabMine}, {"shift+tab", 0, tabIssues},
		{"1", 0, tabMine}, {"2", 0, tabReview}, {"3", 0, tabIssues},
	}
	for _, s := range steps {
		m = keys(t, m, s.k)
		if m.cursor != s.cursor || m.tab != s.tab {
			t.Fatalf("after %q: cursor %d tab %d, want %d %d", s.k, m.cursor, m.tab, s.cursor, s.tab)
		}
	}
}

func TestEnter(t *testing.T) {
	m, fb := fixture(t)

	m = keys(t, cursorTo(t, m, isHeader("acme/api")), "enter")
	if !m.collapsed[m.collapseKey("acme/api")] {
		t.Fatal("enter on a repo folds it")
	}
	m = keys(t, m, "enter")
	if m.collapsed[m.collapseKey("acme/api")] {
		t.Fatal("enter again unfolds it")
	}

	m = keys(t, cursorTo(t, m, isPR(2)), "enter")
	if m.status != "#2 is in review: nothing for an agent to do" || len(fb.starts) != 0 {
		t.Fatalf("status %q", m.status)
	}

	// enter is never held by agents.max_running, for a PR or an issue (below).
	m.cfg.MaxAgents = 1
	m.byName = map[string]herdr.Agent{"fix-acme_web-9": {Name: "fix-acme_web-9", Status: "idle"}}
	m = keys(t, cursorTo(t, m, isPR(1)), "enter")
	if len(fb.starts) != 1 || m.status != "started fix-acme_api-1" {
		t.Fatalf("starts %+v status %q", fb.starts, m.status)
	}
	m.inflight[m.mine[0].Key()] = true
	if m = keys(t, m, "enter"); m.status != "fix-acme_api-1 is already starting" {
		t.Fatalf("status %q", m.status)
	}

	m.byName = map[string]herdr.Agent{"fix-acme_api-1": {Name: "fix-acme_api-1", Status: "idle", PaneID: "p1"}}
	if m = keys(t, m, "enter"); len(fb.focused) != 1 || m.status != "jumped to fix-acme_api-1" {
		t.Fatalf("focused %q status %q", fb.focused, m.status)
	}
	fb.focusErr = errors.New("no such pane")
	if m = keys(t, m, "enter"); m.status != "no such pane" || !m.statusErr {
		t.Fatalf("status %q", m.status)
	}

	m = keys(t, m, "3")
	m = keys(t, cursorTo(t, m, isIssue(3)), "enter")
	if last := fb.starts[len(fb.starts)-1]; last.tab != "issue #3" || last.agent != "iss-acme_web-3" || !strings.Contains(last.prompt, "issues/3") {
		t.Fatalf("issue start %+v", last)
	}

	m.issues = nil
	if _, out := send(keys(t, m, "home"), key("enter")); len(out) != 0 {
		t.Fatal("enter on an empty list does nothing")
	}
}

func TestSpaceFoldsTheGroup(t *testing.T) {
	m, _ := fixture(t)
	m = keys(t, cursorTo(t, m, isPR(2)), " ")
	header := cursorTo(t, m, isHeader("acme/api")).cursor
	if !m.collapsed[m.collapseKey("acme/api")] || m.cursor != header {
		t.Fatalf("fold from a row: collapsed %v cursor %d (header %d)", m.collapsed, m.cursor, header)
	}
	if m = keys(t, m, " "); m.collapsed[m.collapseKey("acme/api")] {
		t.Fatal("space on the header unfolds")
	}
}

func TestWatchKey(t *testing.T) {
	m, _ := fixture(t)
	m = keys(t, cursorTo(t, m, isPR(1)), "w")
	if _, ok := m.watches["acme/api#1"]; !ok || m.status != "watching #1 for new review feedback" {
		t.Fatalf("status %q", m.status)
	}
	if m = keys(t, m, "w"); m.status != "stopped watching #1" {
		t.Fatalf("status %q", m.status)
	}
	m = keys(t, m, "2")
	if m = keys(t, cursorTo(t, m, isPR(5)), "w"); m.status != "watching #5 for a re-request" {
		t.Fatalf("status %q", m.status)
	}
	m = keys(t, m, "3")
	if m = keys(t, cursorTo(t, m, isIssue(3)), "w"); m.status != "watchers follow PRs; issues have none" {
		t.Fatalf("status %q", m.status)
	}
	m.status = ""
	if m = keys(t, cursorTo(t, m, isHeader("acme/web")), "w"); m.status != "" {
		t.Fatalf("w on a header does nothing: %q", m.status)
	}
}

func TestSaveFailureIsShown(t *testing.T) {
	m, _ := fixture(t)
	base, _ := os.UserConfigDir()
	os.MkdirAll(filepath.Dir(base), 0o755)
	os.RemoveAll(base)
	os.WriteFile(base, nil, 0o644)
	m = keys(t, cursorTo(t, m, isPR(1)), "w")
	if !strings.HasPrefix(m.status, "saving watches: ") || !m.statusErr {
		t.Fatalf("status %q", m.status)
	}
	m.cfg.Demo = true
	m.status = ""
	m.save("x", func() error { return errors.New("never called") }, "")
	if m.status != "" {
		t.Fatal("demo mode never writes")
	}
}

func TestOpenKey(t *testing.T) {
	m, fb := fixture(t)
	m = keys(t, cursorTo(t, m, isPR(1)), "o")
	if len(fb.opened) != 1 || fb.opened[0] != m.mine[0].URL {
		t.Fatalf("opened %q", fb.opened)
	}
	fb.openErr = errors.New("no browser")
	if m = keys(t, m, "o"); m.status != "no browser" {
		t.Fatalf("status %q", m.status)
	}
	m = keys(t, cursorTo(t, m, isHeader("acme/api")), "o")
	if len(fb.opened) != 2 {
		t.Fatal("o on a header opens nothing")
	}
}

func TestToggleKeys(t *testing.T) {
	m, _ := fixture(t)
	m = keys(t, m, "s")
	if m.sort != sortUpdated || m.status != "sort: updated" {
		t.Fatalf("sort %v", m.sort)
	}
	m = keys(t, m, "s", "s")
	if m.sort != sortUrgent {
		t.Fatal("sort cycles back")
	}
	m = keys(t, m, "down", "g")
	if m.grouped || m.cursor != 0 {
		t.Fatal("g ungroups and resets the cursor")
	}
	m = keys(t, m, "b", "d")
	if m.hideBots || !m.hideDrafts {
		t.Fatalf("bots %v drafts %v", m.hideBots, m.hideDrafts)
	}
}

func TestFilterInput(t *testing.T) {
	m, _ := fixture(t)
	m = keys(t, m, "/", "#", "2")
	if m.mode != inputFilter || m.filter != "#2" || len(m.items()) != 2 {
		t.Fatalf("mode %v filter %q items %d", m.mode, m.filter, len(m.items()))
	}
	m = keys(t, m, "esc")
	if m.mode != inputNone || m.filter != "" {
		t.Fatal("esc clears the filter")
	}
	m = keys(t, m, "/", "b", "o", "b", "enter")
	if m.mode != inputNone || m.filter != "bob" {
		t.Fatalf("enter keeps the filter: %q", m.filter)
	}
	m = keys(t, m, "?")
	m = keys(t, m, "esc")
	if m.filter != "" || m.help {
		t.Fatal("esc outside input clears the filter and help")
	}
}

func TestPromptInput(t *testing.T) {
	m, fb := fixture(t)
	m = keys(t, cursorTo(t, m, isPR(1)), "p")
	if m.mode != inputNone || m.status != "#1 has no agent to prompt" {
		t.Fatalf("status %q", m.status)
	}
	m.byName = map[string]herdr.Agent{"fix-acme_api-1": {Name: "fix-acme_api-1", Status: "idle"}}
	m = keys(t, m, "p", "h", "i", "enter")
	if len(fb.prompts) != 1 || fb.prompts[0] != "fix-acme_api-1" || m.status != "sent to fix-acme_api-1" {
		t.Fatalf("prompts %q status %q", fb.prompts, m.status)
	}
	m = keys(t, m, "p", "enter")
	if len(fb.prompts) != 1 {
		t.Fatal("an empty prompt is not sent")
	}
	m.filter = "#1"
	m = keys(t, cursorTo(t, m, isPR(1)), "p", "esc")
	if m.mode != inputNone || m.filter != "#1" {
		t.Fatal("esc cancels a prompt and keeps the filter")
	}
	m.filter = ""
	m.mode = inputPrompt
	m.input.SetValue("hello")
	if m = keys(t, cursorTo(t, m, isHeader("acme/api")), "enter"); len(fb.prompts) != 1 || m.mode != inputNone {
		t.Fatal("a prompt with no selected row goes nowhere")
	}
	m = keys(t, cursorTo(t, m, isHeader("acme/api")), "p")
	if m.mode != inputNone {
		t.Fatal("p on a header does nothing")
	}
}

func TestLayoutHelpAndRefreshKeys(t *testing.T) {
	m, _ := fixture(t)
	m.sizes.List = 0.3
	if m = keys(t, m, "="); m.sizes != state.DefaultSizes() || m.status != "layout reset" {
		t.Fatalf("sizes %+v", m.sizes)
	}
	if m = keys(t, m, "?"); !m.help {
		t.Fatal("? shows help")
	}

	m.loading = true
	if m, out := send(m, key("r")); len(out) != 0 || !m.loading {
		t.Fatal("r waits for the poll in flight")
	}
	m.watchedAt = time.Now()
	m, out := send(m, key("R"))
	if len(out) != 0 || !m.watchedAt.IsZero() || m.status != "force refresh: watchers run when GitHub answers" {
		t.Fatal("R during a poll arms the watchers for its answer")
	}
	m.loading = false
	m, out = send(m, key("r"))
	if !m.loading || !has(out, func(msg tea.Msg) bool { _, ok := msg.(prsMsg); return ok }) {
		t.Fatal("r polls")
	}
	m.loading = false
	m, out = send(m, key("R"))
	if !m.loading || !has(out, func(msg tea.Msg) bool { _, ok := msg.(limitsMsg); return ok }) {
		t.Fatal("R polls everything")
	}
}

func TestCloseAgent(t *testing.T) {
	m, fb := fixture(t)
	m.mine, m.review = nil, nil
	if _, out := send(m, key("x")); len(out) != 0 {
		t.Fatal("x with nothing selected does nothing")
	}

	m, _ = fixture(t)
	m = keys(t, cursorTo(t, m, isPR(1)), "x")
	if m.status != "#1 has no agent pane to close" || !m.statusErr {
		t.Fatalf("status %q", m.status)
	}
	m.byName = map[string]herdr.Agent{"fix-acme_api-1": {Name: "fix-acme_api-1", Status: "working", PaneID: "p7"}}
	m.be = fb
	m = keys(t, m, "x")
	if !strings.Contains(m.status, "Close fix-acme_api-1's pane (p7)? It is working!") {
		t.Fatalf("status %q", m.status)
	}
	m = keys(t, m, "down")
	if m.confirmClose != "" || m.status != "kept fix-acme_api-1's pane" {
		t.Fatalf("another key keeps the pane: %q", m.status)
	}
	m = keys(t, cursorTo(t, m, isPR(1)), "x", "x")
	if len(fb.closed) != 1 || fb.closed[0] != "p7" || m.status != "closed fix-acme_api-1's pane" {
		t.Fatalf("closed %q status %q", fb.closed, m.status)
	}
	m.byName["fix-acme_api-1"] = herdr.Agent{Name: "fix-acme_api-1", Status: "idle", PaneID: "p7"}
	if m = keys(t, m, "x"); strings.Contains(m.status, "It is") {
		t.Fatalf("an idle agent needs no warning: %q", m.status)
	}
}

// ---- program ----

func TestRunQuitsOnQ(t *testing.T) {
	testutil.Isolate(t)
	old := newProgram
	t.Cleanup(func() { newProgram = old })
	newProgram = func(m tea.Model, opts ...tea.ProgramOption) *tea.Program {
		return tea.NewProgram(m, append(opts, tea.WithInput(strings.NewReader("q")), tea.WithOutput(io.Discard))...)
	}
	ps, err := agents.LoadPrompts(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := Run(config.Config{Demo: true, HasOmp: true, Interval: time.Minute}, ps, state.Watches{}, nil, state.QueueFront{}, state.Modes{}, state.DefaultSizes(), state.SeenReviews{}); err != nil {
		t.Fatal(err)
	}
}
