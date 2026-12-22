package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/state"
)

// TestAgentAtMatchesTheScreen clicks each agent's name where View draws it, with review
// queue lines above the agents, and expects that agent: a click one row off jumps to the
// wrong pane.
func TestAgentAtMatchesTheScreen(t *testing.T) {
	m := model{
		width: 160, height: 44, sizes: state.DefaultSizes(),
		queue: state.Queue{"acme/api#1", "acme/api#2"},
		agents: []herdr.Agent{
			{Name: "fix-api-1", Status: "done", PaneID: "w1:p1"},
			{Name: "rev-api-2", Status: "blocked", PaneID: "w1:p2"},
			{Status: "working", PaneID: "w2:p1", Title: "my own agent"}, // no name: the pane ID is its target
		},
	}
	screen := strings.Split(ansi.Strip(m.View()), "\n")
	for _, a := range m.agents {
		found := false
		for y, line := range screen {
			i := strings.Index(line, "● "+a.Label())
			if i < 0 || !m.panels().agents.contains(ansi.StringWidth(line[:i]), y) {
				continue // not in the Agents panel
			}
			found = true
			x := ansi.StringWidth(line[:i]) + 2
			if got, ok := m.agentAt(x, y); !ok || got.PaneID != a.PaneID {
				t.Errorf("click on %q at %d,%d: got %q (ok=%v), want pane %s", a.Label(), x, y, got.PaneID, ok, a.PaneID)
			}
		}
		if !found {
			t.Fatalf("%q is not on the screen:\n%s", a.Label(), strings.Join(screen, "\n"))
		}
	}
	for y, line := range screen {
		if i := strings.Index(line, "click a row"); i >= 0 {
			if a, ok := m.agentAt(ansi.StringWidth(line[:i])+1, y); ok {
				t.Errorf("the line above the agents picks %q", a.Label())
			}
		}
	}
}

// withColor renders in true colour on a dark background for the test; tests run without a
// terminal, where lipgloss would drop all styling.
func withColor(t *testing.T) {
	profile, dark := lipgloss.ColorProfile(), lipgloss.HasDarkBackground()
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	t.Cleanup(func() {
		lipgloss.SetColorProfile(profile)
		lipgloss.SetHasDarkBackground(dark)
	})
}

func TestAnimatedLogoKeepsItsTextAndHonorsReducedMotion(t *testing.T) {
	withColor(t)
	m := model{}
	first := m.logoLine(logo[0])
	m.logoFrame = 1
	second := m.logoLine(logo[0])
	if first == second {
		t.Fatal("the wordmark did not change between animation frames")
	}
	for _, frame := range []string{first, second, m.logoLine(logo[1])} {
		if ansi.StringWidth(frame) != ansi.StringWidth(logo[0]) {
			t.Fatal("the animation changed the wordmark width")
		}
	}
	if ansi.Strip(first) != logo[0] || ansi.Strip(second) != logo[0] {
		t.Fatal("the animation changed the wordmark text")
	}
	m.cfg = config.Config{NoAnimation: true}
	still := m.logoLine(logo[0])
	m.logoFrame = 2
	if m.logoLine(logo[0]) != still {
		t.Fatal("reduced motion did not keep the wordmark static")
	}
}

func TestSelectRowTintSurvivesInnerStyles(t *testing.T) {
	withColor(t)
	tint, _, _ := strings.Cut(lipgloss.NewStyle().Background(cSelBg).Render(" "), " ")
	got := selectRow(bad.Render("needs work") + " #412 " + statusPill(0) + " title")
	// Every reset inside the row must be followed by the tint, or the row loses its
	// background from that point on.
	parts := strings.Split(got, "\x1b[0m")
	for i, p := range parts[:len(parts)-1] {
		if !strings.HasPrefix(p, tint) {
			t.Fatalf("segment %d %q does not start with the tint %q (row %q)", i, p, tint, got)
		}
	}
	if parts[len(parts)-1] != "" {
		t.Fatalf("row does not end with a reset: %q", got)
	}
}

func TestPrettyTitleDimsOnlyThePrefix(t *testing.T) {
	withColor(t)
	cases := []struct{ title, prefix, rest string }{
		{"Feat | Auth | rotate refresh tokens", "Feat | Auth | ", "rotate refresh tokens"},
		{"feat(auth): rotate refresh tokens", "feat(auth): ", "rotate refresh tokens"},
		{"fix!: drop the old flag", "fix!: ", "drop the old flag"},
		{"Rate-limit the public search endpoint", "", "Rate-limit the public search endpoint"},
		{"feat: ", "", "feat: "},               // nothing after the prefix: keep it whole
		{"Release: v1.2", "", "Release: v1.2"}, // capitalised words are not a commit type
	}
	for _, c := range cases {
		want := bold.Render(c.rest)
		if c.prefix != "" {
			want = dim.Render(c.prefix) + want
		}
		if got := prettyTitle(c.title, bold); got != want {
			t.Errorf("prettyTitle(%q) = %q, want %q", c.title, got, want)
		}
	}
}
