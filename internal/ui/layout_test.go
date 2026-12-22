package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rohansharmasitoula/cutie/internal/config"
)

func TestListIsTheBiggestPanelAndTheScreenIsFull(t *testing.T) {
	for _, size := range [][2]int{{110, 20}, {110, 24}, {140, 32}, {170, 44}, {260, 80}, {109, 40}, {80, 24}, {200, 19}} {
		m := taskModel(t, config.Config{ClickUp: true, Linear: true}, tabReview)
		m.width, m.height = size[0], size[1]
		if w, h := lipgloss.Size(m.View()); w != m.width || h != m.height {
			t.Errorf("a %dx%d screen is drawn %dx%d", m.width, m.height, w, h)
		}
		p := m.panels()
		if p.list.w != m.width {
			t.Errorf("%v: the list is %d wide", size, p.list.w)
		}
		for _, other := range []rect{p.detail, p.agents, p.usage} {
			if m.wide() && other.w*other.h >= p.list.w*p.list.h {
				t.Errorf("%v: panel %+v is as big as the list %+v", size, other, p.list)
			}
		}
	}
}

func TestDraggingAPanelEdge(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	m.width, m.height = 160, 44
	drag := func(m model, fromX, fromY, toX, toY int) model {
		for _, e := range []tea.MouseMsg{
			{X: fromX, Y: fromY, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress},
			{X: toX, Y: toY, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion},
			{X: toX, Y: toY, Button: tea.MouseButtonNone, Action: tea.MouseActionRelease},
		} {
			next, _ := m.Update(e)
			m = next.(model)
		}
		return m
	}
	near := func(got, want int) bool { return got >= want-1 && got <= want+1 }

	p := m.panels()
	if got := drag(m, 20, p.detail.y, 20, p.detail.y-5).panels(); !near(got.detail.y, p.detail.y-5) {
		t.Errorf("the list's lower edge went to %d, want %d", got.detail.y, p.detail.y-5)
	}
	if got := drag(m, p.agents.x, p.agents.y+3, p.agents.x+10, p.agents.y+3).panels(); !near(got.agents.x, p.agents.x+10) {
		t.Errorf("the detail's right edge went to %d, want %d", got.agents.x, p.agents.x+10)
	}
	if got := drag(m, p.usage.x, p.usage.y+3, p.usage.x-8, p.usage.y+3).panels(); !near(got.usage.x, p.usage.x-8) || got.agents.x != p.agents.x {
		t.Errorf("the agents' right edge went to %d, want %d", got.usage.x, p.usage.x-8)
	}
}
