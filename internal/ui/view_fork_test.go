package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/state"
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
	for _, want := range []string{"✿", "needs work", "#412", "Agents · 6", "─ Usage ─", "Claude", "$48.20 · 331M tokens", "5h "} {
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
	if !strings.Contains(out, "#418") || strings.Contains(out, "─ Usage ─") {
		t.Fatalf("narrow view:\n%s", out)
	}
}

func TestNoViewBeforeTheFirstResize(t *testing.T) {
	if demoModel(t, 0, 0).View() != "" {
		t.Fatal("width 0 should render nothing")
	}
}

// Grouped by author, each Review row names its repo as a repo header would: by its
// short name unless two repos share it. The PR detail names the repo in full.
func TestByAuthorRowsNameTheirRepo(t *testing.T) {
	m, _ := fixture(t)
	docs := func(owner string, n int) github.PR {
		p := reviewPR("docs", n, github.StatusToReview)
		p.Repo, p.Author = owner+"/docs", "bob"
		return p
	}
	m.review = append(m.review, docs("acme", 11), docs("other", 12))
	m = keys(t, m, "2")
	mustHave(t, "rows", screen(m), "acme/docs #11", "other/docs #12")
	want := map[int]string{5: "api", 11: "acme/docs", 12: "other/docs"}
	for _, it := range m.items() {
		if it.pr == nil {
			continue
		}
		row := ansi.Strip(m.renderPR(*it.pr, it.label, it.depth, 120))
		if it.label != want[it.pr.Number] || !strings.Contains(row, " "+want[it.pr.Number]+" #") {
			t.Errorf("#%d labelled %q, row %q", it.pr.Number, it.label, row)
		}
	}
	if title, _ := cursorTo(t, m, isPR(5)).detail(80); title != "acme/api #5 · review readiness" {
		t.Fatalf("title %q", title)
	}
}

// The m hint offers the other mode, and is gone while reviews.autopilot is off, as m
// does nothing then.
func TestTheModeHintOffersTheOtherMode(t *testing.T) {
	m, _ := fixture(t)
	m = keys(t, m, "2")
	m = cursorTo(t, m, isPR(5))
	for _, c := range []struct {
		autopilot bool
		mode      string
		want      string
	}{
		{false, "", ""},
		{false, "autopilot", ""},
		{true, "", " m  autopilot"},
		{true, "autopilot", " m  copilot"},
	} {
		m.cfg.Autopilot = c.autopilot
		m.modes = state.Modes{}
		if c.mode != "" {
			m.modes["acme/api#5"] = c.mode
		}
		hints := ansi.Strip(m.keyHints())
		got := ""
		for _, h := range strings.Split(hints, "   ") {
			if strings.HasPrefix(h, " m ") {
				got = h
			}
		}
		if got != c.want {
			t.Errorf("autopilot %v, mode %q: m hint %q, want %q in %q", c.autopilot, c.mode, got, c.want, hints)
		}
	}
}
