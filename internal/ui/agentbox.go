package ui

import (
	"fmt"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/utils"
)

// The Agents panel is the review queue, one hint line, then a row per agent, scrolled
// together. Pointing at an agent, or clicking it, highlights its row; the keys then act on
// that agent until the mouse leaves the panel, or esc or a key for the list is pressed.
//
// The panel and the list follow each other: resting on an agent selects its PR, issue or
// task in the list, and the agent of the list's selected row is marked in the panel.

// agentID identifies an agent: by pane, since agents you started yourself have no name.
func agentID(a herdr.Agent) string {
	if a.PaneID != "" {
		return a.PaneID
	}
	return a.Name
}

func (m model) agentsBody(w int) []string {
	as := m.sortedAgents()
	l := m.queueLines(w)
	if len(as) == 0 {
		return append(l, dim.Render("no agents running"))
	}
	// firstAgentLine counts on this one line between the queue and the agent rows.
	l = append(l, dim.Render("click a row to jump · x x closes it"))
	selected, _ := m.selectedWork()
	for _, a := range as {
		label := a.Label()
		if a.Name == "" {
			label = dim.Render(label)
		}
		row := utils.Spread(fg(agentColor[a.Status], "●")+" "+label+" "+dim.Render(agentState(a.Status)), dim.Render(utils.Money(a.Cost)), w-1)
		switch {
		case agentID(a) == m.agentSel:
			l = append(l, selectRow(fg(cAccent, "▌")+row))
		case m.agentSel == "" && a.Name != "" && a.Name == selected.agent: // the list's selected row
			l = append(l, selectRow(dim.Render("▌")+row))
		default:
			l = append(l, " "+row)
		}
	}
	return l
}

func (m model) firstAgentLine() int { return len(m.queueLines(0)) + 1 }

// agentsScroll is the first visible line of the panel's body.
func (m model) agentsScroll() int {
	lines := m.firstAgentLine() + len(m.agents)
	return utils.Clamp(m.agentsOffset, 0, lines-m.agentsHeight())
}

func (m model) agentsHeight() int { return m.panels().agents.h - 2 }

// agentsBelow is the number of lines under the panel's lower edge.
func (m model) agentsBelow() int {
	return max(m.firstAgentLine()+len(m.agents)-m.agentsScroll()-m.agentsHeight(), 0)
}

// agentsLine is the body line drawn at x, y.
func (m model) agentsLine(x, y int) (int, bool) {
	p := m.panels().agents
	return y - p.y - 1 + m.agentsScroll(), p.contains(x, y)
}

// agentAt is the agent whose row in the Agents panel is at x, y.
func (m model) agentAt(x, y int) (herdr.Agent, bool) {
	line, ok := m.agentsLine(x, y)
	i := line - m.firstAgentLine()
	if !ok || i < 0 || i >= len(m.agents) {
		return herdr.Agent{}, false
	}
	return m.sortedAgents()[i], true
}

// hovered is the ID of the agent at x, y, or "".
func (m model) hovered(x, y int) string {
	a, _ := m.agentAt(x, y)
	return agentID(a)
}

// scrollAgents moves the panel's text by n lines under the mouse at x, y.
func (m *model) scrollAgents(n, x, y int) {
	m.agentsOffset = m.agentsScroll() + n
	m.agentsOffset = m.agentsScroll()
	m.agentSel = m.hovered(x, y)
}

// selectAgent highlights the i-th agent, or the nearest one, and scrolls to it.
func (m *model) selectAgent(i int) {
	as := m.sortedAgents()
	if len(as) == 0 {
		m.agentSel = ""
		return
	}
	i = utils.Clamp(i, 0, len(as)-1)
	m.agentSel = agentID(as[i])
	m.scrollToAgent(i)
}

// showAgent scrolls the panel to the agent called name.
func (m *model) showAgent(name string) {
	if i := slices.IndexFunc(m.sortedAgents(), func(a herdr.Agent) bool { return a.Name == name }); i >= 0 {
		m.scrollToAgent(i)
	}
}

func (m *model) scrollToAgent(i int) {
	line := m.firstAgentLine() + i
	m.agentsOffset = utils.Clamp(m.agentsScroll(), line-m.agentsHeight()+1, line)
}

// agentRest is how long an agent stays highlighted before the list goes to its row, so
// crossing the panel with the mouse leaves the list alone.
const agentRest = 200 * time.Millisecond

// agentRestMsg says agentRest passed since the agent called id was highlighted.
type agentRestMsg struct{ id string }

func followLater(id string) tea.Cmd {
	return tea.Tick(agentRest, func(time.Time) tea.Msg { return agentRestMsg{id} })
}

// followAgent selects the highlighted agent's PR, issue or task in the list, on whichever
// tab it is, or its group's header when you folded the group. It reports whether the
// selection moved: agents you started yourself have no row, and a filter may hide it.
func (m *model) followAgent() bool {
	_, a, ok := m.selectedAgent()
	if !ok || a.Name == "" || m.mode != inputNone || m.linkMode || m.approvePrompt != nil {
		return false
	}
	if w, _ := m.selectedWork(); w.agent == a.Name {
		return false
	}
	for _, tab := range append([]int{m.tab}, m.tabs()...) {
		c := *m
		c.tab = tab
		unfolded := c
		unfolded.collapsed = nil
		its := unfolded.items()
		i := slices.IndexFunc(its, func(it item) bool { w, _ := it.work(); return w.agent == a.Name })
		if i < 0 {
			continue
		}
		group := its[i].repo
		folded := c.grouped && c.collapsed[c.collapseKey(group)]
		cursor := slices.IndexFunc(c.items(), func(it item) bool {
			w, _ := it.work()
			return w.agent == a.Name || folded && it.header && it.repo == group
		})
		if cursor < 0 || tab == m.tab && cursor == m.cursor {
			return false
		}
		if tab != m.tab {
			m.offset = 0
		}
		m.tab, m.cursor, m.detailOffset, m.confirmClone = tab, cursor, 0, ""
		return true
	}
	return false
}

// selectedAgent is the highlighted agent and its place in the panel.
func (m model) selectedAgent() (int, herdr.Agent, bool) {
	if m.agentSel == "" {
		return 0, herdr.Agent{}, false
	}
	as := m.sortedAgents()
	i := slices.IndexFunc(as, func(a herdr.Agent) bool { return agentID(a) == m.agentSel })
	if i < 0 {
		return 0, herdr.Agent{}, false
	}
	return i, as[i], true
}

// agentKey handles a key while an agent is highlighted; ok is false for any other key,
// which goes to the list and ends the highlight.
func (m model) agentKey(k string) (next model, cmd tea.Cmd, ok bool) {
	i, a, ok := m.selectedAgent()
	if !ok {
		return m, nil, false
	}
	switch k {
	case "up", "k":
		m.selectAgent(i - 1)
	case "down", "j":
		m.selectAgent(i + 1)
	case "pgup":
		m.selectAgent(i - m.agentsHeight())
	case "pgdown":
		m.selectAgent(i + m.agentsHeight())
	case "home":
		m.selectAgent(0)
	case "end":
		m.selectAgent(len(m.agents) - 1)
	case "enter":
		return m.jumpTo(a), nil, true
	case "x":
		next, cmd = m.closePane("", a)
		return next, cmd, true
	case "esc":
		m.agentSel = ""
	default:
		m.followAgent() // the key is meant for the agent's row, even if it came quickly
		m.agentSel = ""
		return m, nil, false
	}
	return m, nil, true
}

func (m model) jumpTo(a herdr.Agent) model {
	if err := m.be.Focus(agentID(a)); err != nil {
		m.setStatus(err.Error(), true)
	} else {
		m.setStatus("jumped to "+a.Label(), false)
	}
	return m
}

// closePane closes a's pane. The first call asks for confirmation (it ends the agent's
// session); a second one for the same pane closes it. key is the work the agent is on.
func (m model) closePane(key string, a herdr.Agent) (model, tea.Cmd) {
	name := a.Label()
	if agentID(m.confirmClose) != agentID(a) {
		m.confirmClose = a
		warning := ""
		if a.Name == "" {
			warning = " cutie did not start it."
		}
		if a.Status == "working" || a.Status == "blocked" {
			warning += " It is " + a.Status + "!"
		}
		m.setStatus(fmt.Sprintf("Close %s's pane (%s)?%s Press x again to close, any other key to keep it.", name, a.PaneID, warning), true)
		return m, nil
	}
	m.confirmClose = herdr.Agent{}
	m.setStatus("closing "+name+"…", false)
	be := m.be
	return m, func() tea.Msg {
		return dispatchMsg{key: key, note: "closed " + name + "'s pane", err: be.Close(a.PaneID)}
	}
}

// dropIdleMotion discards mouse moves that change nothing, so pointing around the screen
// does not redraw it for every cell.
func dropIdleMotion(tm tea.Model, msg tea.Msg) tea.Msg {
	e, isMouse := msg.(tea.MouseMsg)
	m, ok := tm.(model)
	if isMouse && ok && e.Action == tea.MouseActionMotion && m.drag == borderNone && m.hovered(e.X, e.Y) == m.agentSel {
		return nil
	}
	return msg
}
