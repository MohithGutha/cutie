package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
	"github.com/rohansharmasitoula/cutie/internal/utils"
)

func (m model) panelDetail(w int) (string, []string) {
	if m.approvePrompt != nil {
		return m.approvalDetail(w)
	}
	if m.usageView {
		return "Usage · esc closes", m.tokensBody(w)
	}
	if m.linkMode {
		it := m.selectedItem()
		if it == nil || it.issue == nil {
			return "Linked pull requests", nil
		}
		var lines []string
		for i, lp := range it.issue.Linked {
			line := fmt.Sprintf("%s  %s", linkedRef(*it.issue, lp), lp.State)
			if i == m.linkCursor {
				line = selectRow("▌ " + line)
			} else {
				line = "  " + line
			}
			lines = append(lines, line)
		}
		return "Linked pull requests · enter opens · esc closes", lines
	}
	if m.history {
		if len(m.events) == 0 {
			return "History", []string{dim.Render("No events yet")}
		}
		lines := make([]string, 0, len(m.events))
		for i, e := range m.events {
			line := fmt.Sprintf("%s  %s", e.At.Format("15:04"), e.Text)
			if i == m.historyCursor {
				line = selectRow("▌ " + line)
			} else {
				line = "  " + line
			}
			lines = append(lines, line)
		}
		return "History · enter opens · esc closes", lines
	}
	if m.actions {
		var lines []string
		if it := m.selectedItem(); it != nil {
			if it.header {
				lines = append(lines, key("enter", "fold or unfold group"))
			} else {
				lines = append(lines, key("enter", "open or start agent"), key("o", "open in browser"))
				if it.issue != nil && len(it.issue.Linked) > 0 {
					lines = append(lines, key("L", "choose linked pull request"))
				}
				if it.pr != nil {
					lines = append(lines, key("w", "watch or unwatch"))
					if !it.pr.Mine {
						if !it.pr.IsDraft {
							lines = append(lines, key("V", "approve PR on GitHub"))
						}
						lines = append(lines, key("a", "queue or unqueue"), key("m", "change review mode"))
						switch m.queuePos(it.pr.Key()) {
						case 0:
						case 1:
							lines = append(lines, key("<", "keep review first, ahead of priority reviews"), key(">", "move review later"))
						default:
							lines = append(lines, key("<", "move review earlier"), key(">", "move review later"))
						}
					}
				}
			}
		}
		lines = append(lines, key("U", "usage"), key("D", "details on a narrow terminal"), "", "Connection freshness:")
		return "Actions · press a key · esc closes", append(lines, m.freshnessLines()...)
	}
	return m.detail(w)
}

func (m model) scrolledDetail(lines []string, height int) []string {
	height = max(height, 1)
	off := min(max(m.detailOffset, 0), max(len(lines)-height, 0))
	return lines[off:]
}

func (m *model) openEvent(i int) {
	if i < 0 || i >= len(m.events) {
		return
	}
	e := m.events[i]
	if e.Key != "" {
		oldTab, oldCursor := m.tab, m.cursor
		if m.revealWork(e.Key) {
			m.history = false
			return
		}
		m.tab, m.cursor = oldTab, oldCursor
		m.setStatus("The related work item is no longer available", true)
		return
	}
	if e.Agent != "" {
		if err := m.be.Focus(e.Agent); err != nil {
			m.setStatus(err.Error(), true)
		} else {
			m.setStatus("Opened "+e.Agent, false)
			m.history = false
		}
		return
	}
	m.setStatus("This event has no destination", false)
}

func (m model) connectionWarning() string {
	if m.githubErr != "" {
		return "GitHub stale: " + m.githubErr + " · r retries"
	}
	for _, src := range m.sources() {
		if err := m.taskErr[src]; err != "" {
			return src.Name() + " stale: " + err + " · r retries"
		}
	}
	return ""
}

func (m model) freshnessLines() []string {
	var lines []string
	if m.onlySavedPRs() {
		lines = append(lines, "GitHub: saved copy from "+utils.Ago(m.savedAt)+" ago")
	} else if m.refreshed.IsZero() {
		lines = append(lines, "GitHub: not yet refreshed")
	} else {
		lines = append(lines, "GitHub: "+m.refreshed.Local().Format("15:04:05"))
	}
	if m.githubErr != "" {
		lines = append(lines, "GitHub stale: "+m.githubErr)
	}
	for _, src := range []tracker.Source{tracker.ClickUp, tracker.Linear} {
		if _, enabled := m.tasks[src]; !enabled && m.taskUpdated[src].IsZero() && m.taskErr[src] == "" {
			continue
		}
		s := src.Name() + ": "
		if t := m.taskUpdated[src]; !t.IsZero() {
			s += t.Local().Format("15:04:05")
		} else {
			s += "not yet refreshed"
		}
		if m.taskErr[src] != "" {
			s += " · stale: " + m.taskErr[src]
		}
		lines = append(lines, s)
	}
	return lines
}

func (m model) tabAt(x, y int) (int, bool) {
	if list := m.panels().list; m.covered() || y != list.y+1 || !list.contains(x, y) {
		return 0, false
	}
	labels := map[int]string{tabMine: "Mine", tabReview: "Review", tabIssues: "Issues", tabClickUp: "ClickUp", tabLinear: "Linear"}
	counts := map[int]int{tabMine: len(m.mine), tabReview: len(m.review), tabIssues: len(m.issues), tabClickUp: len(m.tasks[tracker.ClickUp]), tabLinear: len(m.tasks[tracker.Linear])}
	pos := 1
	for _, tab := range m.tabs() {
		width := len(fmt.Sprintf(" %s %d ", labels[tab], counts[tab]))
		if x >= pos && x < pos+width {
			return tab, true
		}
		pos += width + 1
	}
	return 0, false
}

func (m model) footerKeyAt(x, y int) (string, bool) {
	if y != headerH+m.mainH()+1 || x < 1 || x >= m.width {
		return "", false
	}
	pos := 1
	for _, hint := range strings.Split(m.keyHints(), "   ") {
		width := ansi.StringWidth(hint)
		if x >= pos && x < pos+width {
			words := strings.Fields(ansi.Strip(hint))
			if len(words) > 0 {
				return words[0], true
			}
		}
		pos += width + 3
	}
	return "", false
}

func (m model) queueAt(x, y int) (string, bool) {
	line, ok := m.agentsLine(x, y)
	i := line - 1 // the queue's title
	if !ok || i < 0 || i >= min(len(m.queue), queueShown) {
		return "", false
	}
	return m.queue[i], true
}

func (m model) actionAt(x, y int) (string, bool) {
	if !m.actions || !m.detailContains(x, y) {
		return "", false
	}
	_, lines := m.panelDetail(m.panels().detail.w - 2)
	i := m.detailLine(y)
	if i < 0 || i >= len(lines) {
		return "", false
	}
	words := strings.Fields(ansi.Strip(lines[i]))
	if len(words) == 0 {
		return "", false
	}
	switch words[0] {
	case "enter", "o", "L", "w", "a", "m", "V", "<", ">", "U", "D":
		return words[0], true
	}
	return "", false
}

func keyMessage(k string) tea.KeyMsg {
	switch k {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "space":
		return tea.KeyMsg{Type: tea.KeySpace}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
}
