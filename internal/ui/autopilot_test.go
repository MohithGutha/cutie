package ui

import (
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/state"
)

// With reviews.autopilot off, m refuses and every review is copilot, also a PR saved as
// autopilot before; nothing shows it as autopilot.
func TestAutopilotOff(t *testing.T) {
	m, fb := fixture(t)
	m.cfg.Autopilot = false
	m.modes = state.Modes{"acme/api#5": "autopilot"} // saved while it was on
	m = keys(t, m, "2")
	m = cursorTo(t, m, isPR(5))
	p := *m.selectedPR()
	if m.modeFor(p) != agents.Copilot {
		t.Fatal("a saved autopilot is copilot while autopilot is off")
	}

	m.byName = map[string]herdr.Agent{"rev-acme-api-5": {Name: "rev-acme-api-5", Status: "working"}}
	next, cmd := m.toggleMode()
	if cmd != nil || next.status != "autopilot is off (reviews.autopilot in the config); reviews wait for your OK" || next.modes["acme/api#5"] != "autopilot" {
		t.Fatalf("status %q modes %v", next.status, next.modes)
	}
	if len(fb.prompts) != 0 {
		t.Fatal("the agent is told nothing")
	}

	m.startCmd(p, "")()
	if len(fb.starts) != 1 || !strings.Contains(fb.starts[0].prompt, "Copilot:") {
		t.Fatalf("start prompt %+v", fb.starts)
	}
	if s := screen(m); strings.Contains(s, "✈") || strings.Contains(s, "on autopilot") || strings.Contains(s, "m copilot/autopilot") {
		t.Fatalf("no autopilot mark, count or key hint:\n%s", s)
	}
	_, l := m.detail(120)
	mustHave(t, "detail", lines(l), "Review mode ✋ co · autopilot is off (reviews.autopilot)")
}
