package ui

import (
	"fmt"

	"github.com/rohansharmasitoula/cutie/internal/github"
)

func (m *model) openLinked(lp github.LinkedPR) {
	key := fmt.Sprintf("%s#%d", lp.Repo, lp.Number)
	if m.revealWork(key) {
		m.linkMode = false
		m.pendingURL = ""
		return
	}
	if lp.URL == "" {
		m.setStatus("Linked pull request is unavailable and has no URL", true)
		return
	}
	m.pendingURL = lp.URL
	m.setStatus("Linked pull request is not in your lists; press o to open it on GitHub", false)
}

func (m model) linkedAt(x, y int) (github.LinkedPR, bool) {
	if m.history || m.actions || m.help || m.linkMode || m.usageView || !m.detailContains(x, y) {
		return github.LinkedPR{}, false
	}
	it := m.selectedItem()
	if it == nil || it.issue == nil {
		return github.LinkedPR{}, false
	}
	// issueDetail has title, metadata, rule, optional labels, then comments.
	first := 4
	if len(it.issue.Labels) > 0 {
		first++
	}
	i := m.detailLine(y) - first
	if i < 0 || i >= len(it.issue.Linked) {
		return github.LinkedPR{}, false
	}
	return it.issue.Linked[i], true
}

// revealWork navigates by the full source-qualified work key, never a displayed number.
func (m *model) revealWork(key string) bool {
	candidate := *m
	candidate.filter = ""
	candidate.hideBots, candidate.hideDrafts = false, false
	candidate.collapsed = map[string]bool{}
	index := func(m model) (int, string) {
		for i, it := range m.items() {
			if w, ok := it.work(); ok && w.key == key {
				return i, it.repo
			}
		}
		return -1, ""
	}
	for _, tab := range candidate.tabs() {
		candidate.tab = tab
		i, group := index(candidate)
		if i < 0 {
			continue
		}
		m.tab, m.offset, m.detailOffset = tab, 0, 0
		m.filter, m.hideBots, m.hideDrafts = "", false, false
		m.narrowDetail = false
		delete(m.collapsed, m.collapseKey(group)) // the other groups stay folded
		m.cursor, _ = index(*m)
		return true
	}
	return false
}
