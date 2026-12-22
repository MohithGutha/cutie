package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
)

// paneBackend records the panes cutie focuses and closes.
type paneBackend struct {
	backend
	focused, closed *[]string
}

func (b paneBackend) Focus(target string) error { *b.focused = append(*b.focused, target); return nil }
func (b paneBackend) Close(pane string) error   { *b.closed = append(*b.closed, pane); return nil }

// agentBoxModel shows n idle agents, more than fit, below a one-review queue.
func agentBoxModel(t *testing.T, n int) (m model, focused, closed *[]string) {
	m = taskModel(t, config.Config{}, tabReview)
	m.width, m.height = 160, 36
	focused, closed = &[]string{}, &[]string{}
	m.be = paneBackend{m.be, focused, closed}
	m.queue = []string{m.review[1].Key()}
	m.agents = nil
	for i := range n {
		m.agents = append(m.agents, herdr.Agent{Title: fmt.Sprintf("agent-%02d", i), Status: "idle", PaneID: fmt.Sprintf("p%02d", i)})
	}
	return m, focused, closed
}

func mouse(m model, x, y int, b tea.MouseButton, a tea.MouseAction) model {
	next, _ := m.Update(tea.MouseMsg{X: x, Y: y, Button: b, Action: a})
	return next.(model)
}

// drawnAt is the agent title drawn on screen row y, and whether the row is highlighted.
func drawnAt(m model, y int) (title string, highlighted bool) {
	line := strings.Split(ansi.Strip(m.View()), "\n")[y]
	i := strings.Index(line, "agent-")
	if i < 0 {
		return "", false
	}
	return line[i : i+len("agent-00")], strings.HasSuffix(line[:i], "▌● ")
}

func TestWheelScrollsAgentsAndHighlightFollowsTheMouse(t *testing.T) {
	m, focused, _ := agentBoxModel(t, 30)
	cursor, box := m.cursor, m.panels().agents
	x, y := box.x+5, box.y+box.h-2
	for range 60 {
		m = mouse(m, x, y, tea.MouseButtonWheelDown, tea.MouseActionPress)
		if title, on := drawnAt(m, y); title != "" && (!on || "p"+title[6:] != m.agentSel) {
			t.Fatalf("the row under the mouse shows %q (highlighted %v), but %q is selected", title, on, m.agentSel)
		}
	}
	if title, _ := drawnAt(m, y); title != "agent-29" {
		t.Errorf("scrolled to the end, the last row is %q", title)
	}
	if m.cursor != cursor {
		t.Error("the wheel over the agents moved the list")
	}
	m = mouse(m, x, y, tea.MouseButtonLeft, tea.MouseActionPress)
	if len(*focused) != 1 || (*focused)[0] != "p29" {
		t.Errorf("clicking the highlighted row jumped to %v, want p29", *focused)
	}
	for range 60 {
		m = mouse(m, x, y, tea.MouseButtonWheelUp, tea.MouseActionPress)
	}
	if key, ok := m.queueAt(x, box.y+2); !ok || key != m.queue[0] {
		t.Error("scrolled back up, the queued review is not clickable")
	}
}

func TestClosingTheHighlightedAgent(t *testing.T) {
	m, _, closed := agentBoxModel(t, 30)
	box := m.panels().agents
	first := box.y + 1 + m.firstAgentLine()
	run := func(cmd tea.Cmd) {
		if cmd != nil {
			cmd()
		}
	}

	m = mouse(m, box.x+5, first, tea.MouseButtonNone, tea.MouseActionMotion)
	m, cmd := press(t, m, "x")
	run(cmd)
	// The mouse moves to another agent before the second x: that one is asked about.
	m = mouse(m, box.x+5, first+1, tea.MouseButtonNone, tea.MouseActionMotion)
	m, cmd = press(t, m, "x")
	run(cmd)
	if len(*closed) != 0 {
		t.Fatalf("closed %v without a second x on the same agent", *closed)
	}
	m, cmd = press(t, m, "x")
	run(cmd)
	if len(*closed) != 1 || (*closed)[0] != "p01" {
		t.Fatalf("closed %v, want p01", *closed)
	}

	// Once its pane is gone the next agent is highlighted, and needs its own two presses.
	next, _ := m.Update(agentsMsg{agents: append([]herdr.Agent{m.agents[0]}, m.agents[2:]...)})
	m = next.(model)
	if m.agentSel != "p02" {
		t.Errorf("after closing p01, %q is highlighted, want p02", m.agentSel)
	}
	m, cmd = press(t, m, "x")
	run(cmd)
	if len(*closed) != 1 {
		t.Errorf("one x closed %v", *closed)
	}
}

func TestKeysMoveTheAgentHighlightUntilTheMouseLeaves(t *testing.T) {
	m, _, _ := agentBoxModel(t, 30)
	box := m.panels().agents
	m = mouse(m, box.x+5, box.y+1+m.firstAgentLine(), tea.MouseButtonNone, tea.MouseActionMotion)
	cursor := m.cursor
	for range 20 {
		m, _ = press(t, m, "down")
	}
	if m.agentSel != "p20" || m.cursor != cursor {
		t.Fatalf("20 downs highlighted %q and moved the list from %d to %d", m.agentSel, cursor, m.cursor)
	}
	seen := false
	for y := box.y + 1; y < box.y+box.h-1; y++ {
		title, on := drawnAt(m, y)
		seen = seen || title == "agent-20" && on
	}
	if !seen {
		t.Error("the highlighted agent is not on the screen")
	}
	m = mouse(m, 5, headerH+3, tea.MouseButtonNone, tea.MouseActionMotion)
	m, _ = press(t, m, "down")
	if m.agentSel != "" || m.cursor != cursor+1 {
		t.Errorf("with the mouse off the panel, down left %q highlighted and the list at %d", m.agentSel, m.cursor)
	}
}

// syncModel is the demo with its agents; Mine is shown and web's rev-acme_web-240 is in Review.
func syncModel(t *testing.T) model {
	m := taskModel(t, config.Config{}, tabMine)
	m.width, m.height = 160, 40
	m.grouped, m.collapsed = true, map[string]bool{}
	next, _ := m.Update(agentsMsg{agents: demoAgents(m.mine, m.review, demoIssues())})
	return next.(model)
}

func pointAt(t *testing.T, m model, name string) model {
	t.Helper()
	box := m.panels().agents
	for y := box.y + 1; y < box.y+box.h-1; y++ {
		if a, ok := m.agentAt(box.x+3, y); ok && a.Name == name {
			return mouse(m, box.x+3, y, tea.MouseButtonNone, tea.MouseActionMotion)
		}
	}
	t.Fatalf("%s is not on the screen", name)
	return m
}

func rest(m model) model {
	next, _ := m.Update(agentRestMsg{m.agentSel})
	return next.(model)
}

func TestRestingOnAnAgentSelectsItsRow(t *testing.T) {
	m := syncModel(t)
	m = pointAt(t, m, "rev-acme_web-240")
	if m.tab != tabMine {
		t.Fatal("the list moved before the mouse rested")
	}
	m = rest(m)
	if p := m.selectedPR(); m.tab != tabReview || p == nil || p.Number != 240 {
		t.Fatalf("tab %d, selected %v, want web #240 in Review", m.tab, p)
	}

	// A folded group stays folded: its header is selected.
	m = pointAt(t, m, "fix-acme_api-412")
	m.collapsed[fmt.Sprintf("%d/acme/api", tabMine)] = true // groups are owner/name in the fork
	m = rest(m)
	if it := m.selectedItem(); m.tab != tabMine || it == nil || !it.header || it.repo != "acme/api" || !m.collapsed[m.collapseKey("acme/api")] {
		t.Errorf("tab %d, selected %+v, want the folded api group in Mine", m.tab, it)
	}
}

func TestAgentHiddenByTheFilterKeepsTheListAndTheFilter(t *testing.T) {
	m := syncModel(t)
	m.filter = "flickers"
	m.cursor = 1
	before := m.selectedPR().Key()
	m = rest(pointAt(t, m, "fix-acme_api-412"))
	if m.filter != "flickers" || m.tab != tabMine || m.selectedPR() == nil || m.selectedPR().Key() != before {
		t.Errorf("filter %q, tab %d, selected %v", m.filter, m.tab, m.selectedPR())
	}
}

func TestQuickKeyActsOnTheHighlightedAgentsRow(t *testing.T) {
	m := pointAt(t, syncModel(t), "rev-acme_web-240")
	m.cfg.Autopilot = true  // the fork offers autopilot only with reviews.autopilot on
	m, _ = press(t, m, "m") // before the mouse rested
	p := m.selectedPR()
	if p == nil || p.Number != 240 || m.modes[p.Key()] == "" {
		t.Errorf("m acted on %v, want web #240 on autopilot", p)
	}
}

func TestListRowDoesNotMoveUnderAPrompt(t *testing.T) {
	m := pointAt(t, syncModel(t), "rev-acme_web-240")
	m.mode = inputPrompt // the prompt goes to the selected row's agent
	before := m.selectedItem()
	m = rest(m)
	if after := m.selectedItem(); m.tab != tabMine || after.repo != before.repo || after.pr != nil {
		t.Errorf("the selection moved to %+v while typing a prompt", after)
	}
}

func TestSelectingARowMarksItsAgent(t *testing.T) {
	m, _, _ := agentBoxModel(t, 30)
	m.agents = append(m.agents, herdr.Agent{Name: prWork(m.review[0]).agent, Status: "done", PaneID: "last"})
	next, _ := m.Update(agentsMsg{agents: m.agents})
	m = next.(model)
	m.cursor = 0 // a group header
	for i := 0; i < len(m.items()) && (m.selectedPR() == nil || m.selectedPR().Key() != m.review[0].Key()); i++ {
		m, _ = press(t, m, "down")
	}
	name := prWork(m.review[0]).agent
	box := m.panels().agents
	for y := box.y + 1; y < box.y+box.h-1; y++ {
		if a, ok := m.agentAt(box.x+3, y); ok && a.Name == name {
			if line := strings.Split(ansi.Strip(m.View()), "\n")[y]; !strings.Contains(line, "▌● "+name) {
				t.Errorf("the agent's row is not marked: %q", line)
			}
			return
		}
	}
	t.Errorf("%s, last of %d agents, was not scrolled to", name, len(m.agents))
}
