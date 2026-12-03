package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/omp"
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
	mustHave(t, "header", screen(m), "24h 835M tok")

	m.stats = &usage.Stats{Cost: -1}
	if strings.Contains(lines(m.tokensBody(48)), "opus") {
		t.Fatal("no tokens, no model split")
	}
}

func TestAgentsShowTokensOrDollars(t *testing.T) {
	m, _ := fixture(t)
	m.agents = []herdr.Agent{
		{Name: "fix-acme-api-1", Status: "working", Cost: -1, Tokens: 1_200_000},
		{Name: "x", Status: "idle", Cost: 2.5, Tokens: -1},
		{Name: "y", Status: "idle", Cost: -1, Tokens: -1},
	}
	m.byName = map[string]herdr.Agent{"fix-acme-api-1": m.agents[0]}
	body := lines(m.agentsBody(60))
	mustHave(t, "agents", body, "total $2.50 · 1M tok", "1M tok", "$2.50")
	mustHave(t, "row", screen(cursorTo(t, m, isPR(1))), "● working 1M tok")
	_, l := m.detail(80)
	mustHave(t, "repo summary", lines(l), "agents on this repo's PRs: 1M tok")
	_, l = cursorTo(t, m, isPR(1)).detail(80)
	mustHave(t, "agent line", lines(l), "Agent fix-acme-api-1 ● working · 1M tok")

	m.agents = []herdr.Agent{{Name: "a", Cost: 3, Tokens: -1}}
	mustHave(t, "dollars only", lines(m.agentsBody(60)), "total $3.00")
	m.agents = []herdr.Agent{{Name: "a", Cost: -1, Tokens: 5_000}}
	mustHave(t, "tokens only", lines(m.agentsBody(60)), "total 5K tok")
	m.agents = []herdr.Agent{{Name: "a", Cost: -1, Tokens: -1}}
	mustHave(t, "nothing known", lines(m.agentsBody(60)), "total $0.00")
}

func TestUsageSourcesOffOrMissing(t *testing.T) {
	m, _ := fixture(t)
	m.cfg.Limits, m.cfg.Spend = config.LimitsNone, config.SpendNone
	body := lines(m.tokensBody(60))
	if strings.Contains(body, "plan limits") || strings.Contains(body, "usage") || strings.Contains(body, "omp") {
		t.Fatalf("sources turned off show nothing:\n%s", body)
	}
	if _, out := send(m, limitTickMsg{}); len(out) != 0 {
		t.Fatal("limits off: no poll")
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
	if body := lines(m.tokensBody(60)); strings.Contains(body, "plan limits") {
		t.Fatalf("limits shown, no placeholder:\n%s", body)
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
		name := "fix-acme-api-" + string(rune('0'+n))
		m.byName[name] = herdr.Agent{Name: name, Status: "working"}
	}
	m.byName["someone-elses-tab"] = herdr.Agent{Name: "someone-elses-tab", Status: "working"} // not cutie's: not counted
	runCmds(t, &m)
	if len(fb.starts) != 5 {
		t.Fatalf("starts = %d, want 5 (3 running + 1 new = 4)", len(fb.starts))
	}
}

func TestOwnAgentsCountsStartsOnTheirWay(t *testing.T) {
	m, _ := fixture(t)
	m.byName = map[string]herdr.Agent{"rev-acme-api-5": {}, "manual": {}}
	m.inflight[m.mine[0].Key()] = true
	m.inflight[m.issues[0].Key()] = true
	m.inflight[m.review[0].Key()] = true // a prompt to a live agent, not a start
	if n := m.ownAgents(); n != 3 {
		t.Fatalf("own agents = %d, want 3 (rev-acme-api-5 live, fix #1 and issue #3 starting)", n)
	}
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

func TestZeroDollarsAreDollars(t *testing.T) {
	m, _ := fixture(t)
	m.stats = &usage.Stats{Cost: 0, Tokens: 0}
	mustHave(t, "header", screen(m), "24h $0.00")
	if got := agentUsage(herdr.Agent{Cost: 0, Tokens: -1}); got != "$0.00" {
		t.Fatalf("an agent that cost nothing: %q", got)
	}
	if got := amount(0, 99); got != "$0.00" {
		t.Fatalf("amount: %q", got)
	}
}
