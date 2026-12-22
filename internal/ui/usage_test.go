package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/omp"
	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
	"github.com/rohansharmasitoula/cutie/internal/usage"
)

func TestTokensWhenTheSourceHasNoPrices(t *testing.T) {
	m, _ := fixture(t)
	m.cfg.Spend = config.SpendClaudeCode
	m.stats = &usage.Stats{Cost: -1, Tokens: 834_510_117, HourlyTokens: []int64{1, 2, 3},
		Models:  []usage.Share{{Name: "opus-5-5", Cost: -1, Tokens: 770_000_000}, {Name: "sonnet-5-5", Cost: -1, Tokens: 64_000_000}, {Name: "haiku-5-5", Cost: -1, Tokens: 510_117}},
		Folders: []usage.Share{{Name: "fpt", Cost: -1, Tokens: 600_000_000}, {Name: "web", Cost: -1, Tokens: 234_510_117}}}
	body := lines(m.tokensBody(48))
	mustHave(t, "usage", body, "835M tokens", "opus 92% · sonnet 8%", "fpt", "600M tok", "235M tok")
	if strings.Contains(body, "$") || strings.Contains(body, "haiku") {
		t.Fatalf("no dollars without prices, and shares under 1%% are left out:\n%s", body)
	}
	mustHave(t, "header", screen(m), "835M tok 24h")

	m.stats = &usage.Stats{Cost: -1}
	if strings.Contains(lines(m.tokensBody(48)), "opus") {
		t.Fatal("no tokens, no model split")
	}
}

func TestAgentsShowTokensOrDollars(t *testing.T) {
	m, _ := fixture(t)
	m.agents = []herdr.Agent{
		{Name: "fix-acme_api-1", Status: "working", Cost: -1, Tokens: 1_200_000},
		{Name: "x", Status: "idle", Cost: 2.5, Tokens: -1},
		{Name: "y", Status: "idle", Cost: -1, Tokens: -1},
	}
	m.byName = map[string]herdr.Agent{"fix-acme_api-1": m.agents[0]}
	body := lines(m.agentsBody(60))
	mustHave(t, "agents", body, "fix-acme_api-1 working", "1M tok", "$2.50")
	if got := m.agentsTitle(); got != "Agents · 3 · $2.50 · 1M tok" {
		t.Fatalf("title %q", got)
	}
	mustHave(t, "row", screen(cursorTo(t, m, isPR(1))), "● working 1M tok")
	_, l := m.detail(80)
	mustHave(t, "repo summary", lines(l), "agents used 1M tok")
	_, l = cursorTo(t, m, isPR(1)).detail(80)
	mustHave(t, "agent line", lines(l), "agent       working · 1M tok")

	for _, c := range []struct {
		a    herdr.Agent
		want string
	}{
		{herdr.Agent{Name: "a", Cost: 3, Tokens: -1}, "Agents · 1 · $3.00"},      // dollars only
		{herdr.Agent{Name: "a", Cost: -1, Tokens: 5_000}, "Agents · 1 · 5K tok"}, // tokens only
		{herdr.Agent{Name: "a", Cost: -1, Tokens: -1}, "Agents · 1 · $0.00"},     // nothing known
	} {
		if m.agents = []herdr.Agent{c.a}; m.agentsTitle() != c.want {
			t.Errorf("title %q, want %q", m.agentsTitle(), c.want)
		}
	}
}

func TestUsageSourcesOffOrMissing(t *testing.T) {
	m, _ := fixture(t)
	m.cfg.Limits, m.cfg.Spend = config.LimitsNone, config.SpendNone
	_, body, _ := strings.Cut(lines(m.tokensBody(60)), "Claude") // usage.limits is Claude's; GPT has its own section
	if strings.Contains(body, "plan limits") || strings.Contains(body, "usage") || strings.Contains(body, "omp") {
		t.Fatalf("sources turned off show nothing:\n%s", body)
	}
	if _, out := send(m, limitTickMsg{}); has(out, func(msg tea.Msg) bool { _, ok := msg.(limitsMsg); return ok }) {
		t.Fatal("limits off: no poll") // GPT limits poll on the same tick
	}
	if _, out := send(m, statsTickMsg{}); len(out) != 0 {
		t.Fatal("usage off: no poll")
	}

	m.cfg.Limits, m.cfg.Spend, m.cfg.HasOmp = config.LimitsOmp, config.SpendOmp, false
	mustHave(t, "no omp", lines(m.tokensBody(60)), "plan limits come from omp, which is not installed", "usage comes from omp, which is not installed")

	m.cfg.Spend = config.SpendClaudeCode
	mustHave(t, "Claude Code without omp", lines(m.tokensBody(60)), "usage loading…")
	if _, out := send(m, statsTickMsg{}); !has(out, func(msg tea.Msg) bool { _, ok := msg.(statsMsg); return ok }) {
		t.Fatal("Claude Code usage is read without omp")
	}
	m.cfg.HasOmp, m.limits = true, []omp.Limit{{Window: "5h", Used: 0.1}}
	if _, body, _ := strings.Cut(lines(m.tokensBody(60)), "Claude"); strings.Contains(body, "plan limits") {
		t.Fatalf("limits shown, no placeholder:\n%s", body)
	}
}

// The panel names the spending guard only when it can fire: it needs the 5 hour window,
// which comes from omp with usage.limits = "omp".
func TestThePanelPromisesAGuardOnlyWhenOneCanFire(t *testing.T) {
	m, _ := fixture(t)
	body := lines(m.tokensBody(80))
	mustHave(t, "omp limits", body, "pause at 5h ≥ 85%")
	if strings.Contains(body, "no spending guard") {
		t.Fatalf("omp limits on: the guard is there:\n%s", body)
	}
	if !strings.Contains(lines(helpLines()), `The guard needs omp and usage.limits = "omp".`) {
		t.Error("help says what the guard needs")
	}

	for name, set := range map[string]func(m *model){
		"limits none": func(m *model) { m.cfg.Limits = config.LimitsNone },
		"no omp":      func(m *model) { m.cfg.HasOmp = false },
	} {
		mm := m
		set(&mm)
		body := lines(mm.tokensBody(80))
		if strings.Contains(body, "pause at") || !strings.Contains(body, "watchers: next check soon · no spending guard (no 5h limit to watch)") {
			t.Errorf("%s: no guard can fire, and the panel says so:\n%s", name, body)
		}
	}
}

func TestTheCapHoldsNewAgents(t *testing.T) {
	m, fb := fixture(t)
	m.cfg.MaxAgents = 4
	m.mine, m.review = nil, nil // the fixture's review PR is acme/api#5, the same key as mine #5 below
	for n := 1; n <= 6; n++ {
		p := minePR("api", n)
		m.mine = append(m.mine, p)
		m.watches[p.Key()] = ""
	}
	runCmds(t, &m)
	if len(fb.starts) != 4 {
		t.Fatalf("starts = %d, want 4", len(fb.starts))
	}
	held := 0
	for _, p := range m.mine {
		if m.watches[p.Key()] == "" {
			held++
		}
	}
	if held != 2 || m.events[0].Text != "watchers checked 6 PR(s) · 4 woken · 2 waiting: 4 agents already running (agents.max_running)" {
		t.Fatalf("held %d, activity %q", held, m.events[0].Text)
	}
	mustHave(t, "watchers line", lines(m.tokensBody(80)), "at most 4 agents")

	// The four now run; one finishes: one more may start, the other still waits.
	m.inflight = map[string]bool{}
	m.byName = map[string]herdr.Agent{}
	for n := 1; n <= 3; n++ {
		name := "fix-acme_api-" + string(rune('0'+n))
		m.byName[name] = herdr.Agent{Name: name, Status: "working"}
	}
	m.byName["someone-elses-tab"] = herdr.Agent{Name: "someone-elses-tab", Status: "working"} // not cutie's: not counted
	runCmds(t, &m)
	if len(fb.starts) != 5 {
		t.Fatalf("starts = %d, want 5 (3 running + 1 new = 4)", len(fb.starts))
	}
}

// Issue agents count toward agents.max_running. A watcher's follow-up to an open agent
// of your own PR goes at the cap, and is not a new start, so it does not use up room.
func TestTheCapCountsIssueAgentsAndLetsFollowUpsThrough(t *testing.T) {
	m, fb := fixture(t)
	m.mine, m.review = []github.PR{minePR("api", 1), minePR("api", 7), minePR("api", 8)}, nil
	open := map[string]herdr.Agent{
		"fix-acme_api-1": {Name: "fix-acme_api-1", Status: "idle"},
		"iss-acme_web-3": {Name: "iss-acme_web-3", Status: "working"},
	}
	run := func(limit int) {
		t.Helper()
		m.cfg.MaxAgents = limit
		m.byName, m.inflight = open, map[string]bool{}
		for _, p := range m.mine {
			m.watches[p.Key()] = ""
		}
		runCmds(t, &m)
	}

	run(2) // the issue agent and fix-acme_api-1: at the cap
	if !slices.Equal(fb.prompts, []string{"fix-acme_api-1"}) || len(fb.starts) != 0 {
		t.Fatalf("at the cap: prompts %v, %d starts", fb.prompts, len(fb.starts))
	}
	mustHave(t, "activity", m.events[0].Text, "1 woken", "2 waiting: 2 agents already running")

	run(3) // room for one
	if !slices.Equal(fb.prompts, []string{"fix-acme_api-1", "fix-acme_api-1"}) || len(fb.starts) != 1 || fb.starts[0].agent != "fix-acme_api-7" {
		t.Fatalf("one below the cap: prompts %v, starts %d", fb.prompts, len(fb.starts))
	}
}

func TestOwnAgentsCountsStartsOnTheirWay(t *testing.T) {
	m, _ := fixture(t)
	m.byName = map[string]herdr.Agent{"rev-acme_api-5": {}, "manual": {}}
	m.inflight[m.mine[0].Key()] = true
	m.inflight[m.issues[0].Key()] = true
	m.inflight[m.review[0].Key()] = true // a prompt to a live agent, not a start
	task := tracker.Task{Source: tracker.Linear, ID: "1", Ref: "ENG-1"}
	m.tasks = map[tracker.Source][]tracker.Task{tracker.Linear: {task, {Source: tracker.Linear, ID: "2", Ref: "ENG-2"}}}
	m.inflight[task.Key()] = true
	if n := m.ownAgents(); n != 4 {
		t.Fatalf("own agents = %d, want 4 (rev-acme_api-5 live, fix #1, issue #3 and ENG-1 starting)", n)
	}
	m.tasks = nil
	m.cfg.MaxAgents = 0
	p := minePR("api", 9)
	m.mine = []github.PR{p}
	m.watches[p.Key()] = ""
	m.inflight = map[string]bool{}
	m.byName = map[string]herdr.Agent{}
	m.watchedAt = time.Time{}
	runCmds(t, &m)
	if len(m.events) == 0 || strings.Contains(m.events[0].Text, "max_running") {
		t.Fatal("no cap: nothing waits")
	}
}

// A started agent counts toward agents.max_running from the moment herdr took it until
// the agent list shows it, or for startGrace, so a watcher run in between cannot pass
// the cap.
func TestAJustStartedAgentCountsTowardTheCap(t *testing.T) {
	m, fb := fixture(t)
	m.cfg.MaxAgents = 2
	open := herdr.Agent{Name: "fix-acme_api-1", Status: "idle"}
	m.queue = state.Queue{"acme/api#5"}
	m = feed(t, m, agentsMsg{agents: []herdr.Agent{open}})
	if len(fb.starts) != 1 || fb.starts[0].agent != "rev-acme_api-5" || len(m.inflight) != 0 {
		t.Fatalf("the queue starts the review: %+v inflight %v", fb.starts, m.inflight)
	}

	p := minePR("web", 2)
	m.mine = append(m.mine, p)
	m.watches[p.Key()] = ""
	runCmds(t, &m)
	if len(fb.starts) != 1 || m.ownAgents() != 2 {
		t.Fatalf("a third agent under a cap of 2: started %s, own agents %d", fb.starts[len(fb.starts)-1].agent, m.ownAgents())
	}
	mustHave(t, "activity", m.events[0].Text, "1 waiting: 2 agents already running (agents.max_running)")

	// The list shows it: it counts as an open agent, once. When it closes, it no longer counts.
	review := herdr.Agent{Name: "rev-acme_api-5", Status: "working"}
	if m = feed(t, m, agentsMsg{agents: []herdr.Agent{open, review}}); m.ownAgents() != 2 {
		t.Fatalf("listed: own agents %d, want 2", m.ownAgents())
	}
	// herdr can list a new agent before its start returns: it still counts once.
	if m, _ = send(m, dispatchMsg{key: "acme/api#5", started: "rev-acme_api-5"}); m.ownAgents() != 2 {
		t.Fatalf("listed before the start returned: own agents %d, want 2", m.ownAgents())
	}
	if m = feed(t, m, agentsMsg{agents: []herdr.Agent{open}}); m.ownAgents() != 1 {
		t.Fatalf("closed: own agents %d, want 1", m.ownAgents())
	}

	// A start herdr refused opened nothing, so it does not count.
	if m, _ = send(m, dispatchMsg{key: "acme/web#2", started: "fix-acme_web-2", err: errors.New("no pane")}); m.ownAgents() != 1 {
		t.Fatalf("a failed start: own agents %d, want 1", m.ownAgents())
	}

	// A start the list never shows stops counting after startGrace.
	m, _ = send(m, dispatchMsg{key: "acme/web#2", started: "fix-acme_web-2"})
	if m.ownAgents() != 2 {
		t.Fatalf("just started: own agents %d, want 2", m.ownAgents())
	}
	m.started["fix-acme_web-2"] = time.Now().Add(-startGrace)
	if m.ownAgents() != 1 {
		t.Fatalf("after startGrace: own agents %d, want 1", m.ownAgents())
	}
	if m = feed(t, m, agentsMsg{agents: []herdr.Agent{open}}); len(m.started) != 0 {
		t.Fatalf("the list forgets old starts: %v", m.started)
	}
}

func TestZeroDollarsAreDollars(t *testing.T) {
	m, _ := fixture(t)
	m.stats = &usage.Stats{Cost: 0, Tokens: 0}
	mustHave(t, "header", screen(m), "$0.00 24h")
	if got := agentUsage(herdr.Agent{Cost: 0, Tokens: -1}); got != "$0.00" {
		t.Fatalf("an agent that cost nothing: %q", got)
	}
	if got := amount(0, 99); got != "$0.00" {
		t.Fatalf("amount: %q", got)
	}
}
