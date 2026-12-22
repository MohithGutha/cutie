package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/state"
)

// With reviews.autopilot off, m refuses and every review is copilot, also a PR saved as
// autopilot before; nothing shows it as autopilot. A live agent told autopilot before is
// told copilot by the next agent list, and the saved mode goes.
func TestAutopilotOff(t *testing.T) {
	m, fb := fixture(t)
	m.cfg.Autopilot = false
	m.modes = state.Modes{"acme/api#5": "autopilot"} // saved while it was on
	if err := m.modes.Save(); err != nil {
		t.Fatal(err)
	}
	m = keys(t, m, "2")
	m = cursorTo(t, m, isPR(5))
	p := *m.selectedPR()
	if m.modeFor(p) != agents.Copilot {
		t.Fatal("a saved autopilot is copilot while autopilot is off")
	}

	m.byName = map[string]herdr.Agent{"rev-acme_api-5": {Name: "rev-acme_api-5", Status: "working"}}
	next, cmd := m.toggleMode()
	if cmd != nil || next.status != "autopilot is off (reviews.autopilot in the config); reviews wait for your OK" || next.modes["acme/api#5"] != "autopilot" {
		t.Fatalf("status %q modes %v", next.status, next.modes)
	}
	if len(fb.prompts) != 0 {
		t.Fatal("m tells the agent nothing; the agent list does, below")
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

	// herdr does not prompt an agent waiting for you: it keeps its saved mode, and a
	// later agent list tells it.
	agent := herdr.Agent{Name: "rev-acme_api-5", Status: "blocked"}
	m = feed(t, m, agentsMsg{agents: []herdr.Agent{agent}})
	if len(fb.texts) != 0 || m.modes["acme/api#5"] != "autopilot" {
		t.Fatalf("blocked: told %q, modes %v", fb.texts, m.modes)
	}
	agent.Status = "working"
	m = feed(t, m, agentsMsg{agents: []herdr.Agent{agent}})
	if !slices.Equal(fb.texts, []string{agents.ModeChange(agents.Copilot)}) || !slices.Equal(fb.prompts, []string{"rev-acme_api-5"}) {
		t.Fatalf("the agent is told copilot: %q %q", fb.prompts, fb.texts)
	}
	if saved, _ := state.LoadModes(); len(m.modes) != 0 || len(saved) != 0 {
		t.Fatalf("the saved autopilot goes: modes %v saved %v", m.modes, saved)
	}
	mustHave(t, "activity", eventTexts(m), "told rev-acme_api-5 copilot: reviews.autopilot is off")
	if m = feed(t, m, agentsMsg{agents: []herdr.Agent{agent}}); len(fb.texts) != 1 {
		t.Fatalf("told once: %q", fb.texts)
	}

	// With the gate on, a saved autopilot is the PR's mode: nothing is sent.
	m.cfg.Autopilot = true
	m.modes["acme/api#5"] = "autopilot"
	if m = feed(t, m, agentsMsg{agents: []herdr.Agent{agent}}); len(fb.texts) != 1 || m.modes["acme/api#5"] != "autopilot" {
		t.Fatalf("gate on: told %q, modes %v", fb.texts, m.modes)
	}
}

// A copilot notice herdr fails to deliver says the agent may still post, and what to do.
func TestAFailedCopilotNoticeIsShown(t *testing.T) {
	m, fb := fixture(t)
	m.modes = state.Modes{"acme/api#5": "autopilot"}
	if err := m.modes.Save(); err != nil {
		t.Fatal(err)
	}
	fb.promptErr = errors.New("no such agent")
	m = feed(t, m, agentsMsg{agents: []herdr.Agent{{Name: "rev-acme_api-5", Status: "idle"}}})
	want := "telling rev-acme_api-5 copilot (reviews.autopilot is off): no such agent; it may still post on autopilot, so tell it in its pane"
	if !m.statusErr || m.status != want {
		t.Fatalf("status %q", m.status)
	}
	if !slices.ContainsFunc(m.events, func(e Event) bool { return e.Kind == EventBad && e.Text == want }) {
		t.Fatalf("the failure stays in Activity: %v", eventTexts(m))
	}
	if !m.queueAfter.IsZero() || len(m.inflight) != 0 {
		t.Fatalf("a refused notice starts no settle wait: queueAfter %v inflight %v", m.queueAfter, m.inflight)
	}
	// Nothing reached the agent, so its saved autopilot stays and the next list tells it again.
	if saved, _ := state.LoadModes(); m.modes["acme/api#5"] != "autopilot" || saved["acme/api#5"] != "autopilot" {
		t.Fatalf("modes %v saved %v", m.modes, saved)
	}
	fb.promptErr = nil
	m = feed(t, m, agentsMsg{agents: []herdr.Agent{{Name: "rev-acme_api-5", Status: "idle"}}})
	if len(fb.texts) != 2 || fb.texts[1] != agents.ModeChange(agents.Copilot) {
		t.Fatalf("told again: %q", fb.texts)
	}
	if saved, _ := state.LoadModes(); len(m.modes) != 0 || len(saved) != 0 {
		t.Fatalf("the saved autopilot goes once told: modes %v saved %v", m.modes, saved)
	}
}

// A PR with a start or prompt on its way is not told yet, and its mark stays for that
// start to clear.
func TestNoCopilotNoticeWhileAStartIsOnItsWay(t *testing.T) {
	m, fb := fixture(t)
	m.modes = state.Modes{"acme/api#5": "autopilot"}
	m.inflight["acme/api#5"] = true
	m = feed(t, m, agentsMsg{agents: []herdr.Agent{{Name: "rev-acme_api-5", Status: "idle"}}})
	if len(fb.texts) != 0 || !m.inflight["acme/api#5"] || m.modes["acme/api#5"] != "autopilot" {
		t.Fatalf("told %q inflight %v modes %v", fb.texts, m.inflight, m.modes)
	}

	// A notice on its way marks the PR too, so the next list does not send a second one.
	delete(m.inflight, "acme/api#5")
	m, out := send(m, agentsMsg{agents: []herdr.Agent{{Name: "rev-acme_api-5", Status: "idle"}}})
	if !m.inflight["acme/api#5"] || len(fb.texts) != 1 {
		t.Fatalf("inflight %v told %q", m.inflight, fb.texts)
	}
	if m, _ = send(m, agentsMsg{agents: []herdr.Agent{{Name: "rev-acme_api-5", Status: "idle"}}}); len(fb.texts) != 1 {
		t.Fatalf("told twice: %q", fb.texts)
	}
	for _, msg := range out {
		m = feed(t, m, msg)
	}
	if len(m.inflight) != 0 || len(m.modes) != 0 {
		t.Fatalf("inflight %v modes %v once told", m.inflight, m.modes)
	}
}
