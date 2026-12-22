package ui

import "github.com/rohansharmasitoula/cutie/internal/utils"

const (
	headerH = 2
	footerH = 2
)

// rect is a panel's place on the screen, its border included.
type rect struct{ x, y, w, h int }

// contains reports whether x, y is inside the panel's border.
func (r rect) contains(x, y int) bool {
	return x > r.x && x < r.x+r.w-1 && y > r.y && y < r.y+r.h-1
}

// panels says where each panel is; drawing, clicks and dragging all use it.
type panels struct{ list, detail, agents, usage rect }

func (m model) mainH() int { return max(m.height-headerH-footerH, 6) }

// wide: there is room for the panels below the list.
func (m model) wide() bool { return m.width >= 110 && m.mainH() >= 16 }

// covered: on a small screen the detail panel is open, in place of the list.
func (m model) covered() bool {
	return !m.wide() && (m.narrowDetail || m.history || m.actions || m.linkMode || m.usageView || m.help || m.approvePrompt != nil)
}

// panels puts the list across the full width on top, and the detail, agents and usage side
// by side below it. On a small screen the list and the detail take turns.
func (m model) panels() panels {
	full := rect{0, headerH, m.width, m.mainH()}
	if !m.wide() {
		return panels{list: full, detail: full}
	}
	share := func(total int, part float64, least int) int {
		return utils.Clamp(int(float64(total)*part), least, total-least)
	}
	listH := share(full.h, m.sizes.List, 6)
	y, h := full.y+listH, full.h-listH
	detailW := share(m.width, m.sizes.Detail, 32)
	agentsW := share(m.width-detailW, m.sizes.Agents, 14)
	return panels{
		list:   rect{0, full.y, m.width, listH},
		detail: rect{0, y, detailW, h},
		agents: rect{detailW, y, agentsW, h},
		usage:  rect{detailW + agentsW, y, m.width - detailW - agentsW, h},
	}
}

// detailContains reports whether x, y is inside the detail panel.
func (m model) detailContains(x, y int) bool {
	return (m.wide() || m.covered()) && m.panels().detail.contains(x, y)
}

// detailLine is the line of the detail text drawn at screen row y.
func (m model) detailLine(y int) int { return y - m.panels().detail.y - 1 + m.detailOffset }

// border is a draggable edge between panels.
type border int

const (
	borderNone   border = iota
	borderList          // list / the panels below it
	borderDetail        // detail | agents
	borderAgents        // agents | usage
)

// borderAt reports which panel edge (either of its two border cells) is at x, y.
func (m model) borderAt(x, y int) border {
	near := func(v, edge int) bool { return v == edge-1 || v == edge }
	p := m.panels()
	switch {
	case !m.wide() || y >= p.detail.y+p.detail.h:
		return borderNone
	case near(y, p.detail.y):
		return borderList
	case y > p.detail.y && near(x, p.agents.x):
		return borderDetail
	case y > p.detail.y && near(x, p.usage.x):
		return borderAgents
	}
	return borderNone
}

// dragTo moves the dragged border to x, y.
func (m *model) dragTo(x, y int) {
	frac := func(v, total int) float64 { return float64(v) / float64(max(total, 1)) }
	p := m.panels()
	switch m.drag {
	case borderList:
		m.sizes.List = frac(y-headerH, m.mainH())
	case borderDetail:
		m.sizes.Detail = frac(x, m.width)
	case borderAgents:
		m.sizes.Agents = frac(x-p.agents.x, m.width-p.agents.x)
	}
}

// listHeight is the number of item rows the list panel shows (borders and tab bar excluded).
func (m model) listHeight() int { return max(m.panels().list.h-3, 1) }

// scroll returns the first visible item, keeping the cursor on screen and showing the
// group header above the first row of a group.
func (m model) scroll() int {
	h := m.listHeight()
	n := len(m.items())
	off := m.offset
	cur := m.cursor
	if cur <= off {
		off = cur
		if its := m.items(); cur > 0 && cur < len(its) && !its[cur].header && its[cur-1].header {
			off = cur - 1
		}
	}
	if cur >= off+h {
		off = cur - h + 1
	}
	return max(min(off, n-h), 0)
}

func (m model) itemAt(x, y int) (int, bool) {
	list := m.panels().list
	i := y - list.y - 2 + m.offset // panel border and tab bar
	if m.covered() || !list.contains(x, y) || y < list.y+2 || i >= len(m.items()) {
		return 0, false
	}
	return i, true
}
