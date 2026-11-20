package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
)

// demoModel is the dashboard filled with demo data, as after the first polls.
func demoModel(t *testing.T, w, h int) model {
	t.Helper()
	m, _ := newTestModel(t, config.Config{Demo: true, HasOmp: true})
	m.mine, m.review = demoPRs()
	m.issues = demoIssues()
	limits, stats, rate := demoUsage()
	m.limits, m.stats, m.rate = limits, &stats, rate
	m.agents = demoAgents(m.mine, m.review, m.issues)
	m.byName = map[string]herdr.Agent{}
	for _, a := range m.agents {
		m.byName[a.Name] = a
	}
	m.login, m.loading = "you", false
	m.width, m.height = w, h
	return m
}

func TestWideViewShowsEveryPanel(t *testing.T) {
	out := ansi.Strip(demoModel(t, 180, 46).View())
	for _, want := range []string{"✿ cutie", "needs work", "#412", "Agents · 5", "Claude · 24h", "$48.20 · 331M tokens", "Activity", "5h "} {
		if !strings.Contains(out, want) {
			t.Errorf("view lacks %q", want)
		}
	}
	for i, line := range strings.Split(out, "\n") {
		if w := ansi.StringWidth(line); w > 180 {
			t.Fatalf("line %d is %d wide, screen is 180", i, w)
		}
	}
}

func TestNarrowViewKeepsTheListOnly(t *testing.T) {
	out := ansi.Strip(demoModel(t, 80, 30).View())
	if !strings.Contains(out, "#412") || strings.Contains(out, "Claude · 24h") {
		t.Fatalf("narrow view:\n%s", out)
	}
}

func TestNoViewBeforeTheFirstResize(t *testing.T) {
	if demoModel(t, 0, 0).View() != "" {
		t.Fatal("width 0 should render nothing")
	}
}
