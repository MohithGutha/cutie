package ui

import (
	"fmt"
	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
	"github.com/rohansharmasitoula/cutie/internal/utils"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// The cutie palette: a jade green accent, with pastel colours that each mean one thing.
// Every colour has a shade for dark terminals and one for light ones; lipgloss picks by the
// terminal's background. Red is kept for what needs you now.
var (
	cAccent   = lipgloss.AdaptiveColor{Dark: "#3DDBA4", Light: "#00866B"} // jade: brand, focus, keys
	cLavender = lipgloss.AdaptiveColor{Dark: "#C4A7E7", Light: "#7E57C2"} // reviews you owe, autopilot, labels
	cSky      = lipgloss.AdaptiveColor{Dark: "#89B4FA", Light: "#1E66F5"} // waiting on others, links, watching
	cGood     = lipgloss.AdaptiveColor{Dark: "#A6E3A1", Light: "#2E7D32"} // a softer, yellower green than the accent
	cWarn     = lipgloss.AdaptiveColor{Dark: "#F9E2AF", Light: "#B26A00"}
	cBad      = lipgloss.AdaptiveColor{Dark: "#FF7B72", Light: "#CF222E"}
	cText     = lipgloss.AdaptiveColor{Dark: "#CDD6F4", Light: "#4C4F69"}
	cDim      = lipgloss.AdaptiveColor{Dark: "#7F849C", Light: "#8C8FA1"}
	cFaint    = lipgloss.AdaptiveColor{Dark: "#45475A", Light: "#CCD0DA"} // borders, meter tracks, rules, keycaps
	cSelBg    = lipgloss.AdaptiveColor{Dark: "#1D3B3F", Light: "#DDF2EF"} // the selected row: a teal tint of the accent

	bold   = lipgloss.NewStyle().Bold(true)
	plain  = lipgloss.NewStyle()
	dim    = lipgloss.NewStyle().Foreground(cDim)
	faint  = lipgloss.NewStyle().Foreground(cFaint)
	accent = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	good   = lipgloss.NewStyle().Foreground(cGood)
	warn   = lipgloss.NewStyle().Foreground(cWarn)
	bad    = lipgloss.NewStyle().Foreground(cBad)
	keycap = lipgloss.NewStyle().Foreground(cText).Background(cFaint)

	agentColor = map[string]lipgloss.TerminalColor{
		"working": cGood, "blocked": cBad, "idle": cWarn, "done": cSky, "unknown": cDim,
	}
)

// tone is a colour with the soft background its pill sits on.
type tone struct{ fg, bg lipgloss.AdaptiveColor }

var (
	toneBad      = tone{cBad, lipgloss.AdaptiveColor{Dark: "#4C2328", Light: "#FFE4E1"}}
	toneWarn     = tone{cWarn, lipgloss.AdaptiveColor{Dark: "#4A3F24", Light: "#FFF1D6"}}
	toneGood     = tone{cGood, lipgloss.AdaptiveColor{Dark: "#23402B", Light: "#E3F4E1"}}
	toneLavender = tone{cLavender, lipgloss.AdaptiveColor{Dark: "#3A2F52", Light: "#EEE5FA"}}
	toneSky      = tone{cSky, lipgloss.AdaptiveColor{Dark: "#22324F", Light: "#E1EAFD"}}
	toneDim      = tone{cDim, lipgloss.AdaptiveColor{Dark: "#2A2B3C", Light: "#ECEDF2"}}

	// statusTone: red when you must act, lavender for a review you owe, sky while others
	// are on it, amber for news that needs nothing yet, grey when it is settled.
	statusTone = map[github.Status]tone{
		github.StatusDraft:           toneDim,
		github.StatusInReview:        toneSky,
		github.StatusNeedsWork:       toneBad,
		github.StatusApproved:        toneGood,
		github.StatusToReview:        toneLavender,
		github.StatusReRequested:     toneBad,
		github.StatusReviewedUpdated: toneWarn,
		github.StatusReviewed:        toneDim,
	}
)

func statusColor(s github.Status) lipgloss.TerminalColor { return statusTone[s].fg }

// pillW fits the longest status label ("new commits") with a space either side.
const pillW = 13

// pill is a label on its tone's soft background.
func pill(t tone, label string) string {
	return lipgloss.NewStyle().Foreground(t.fg).Background(t.bg).Render(" " + label + " ")
}

// statusPill is the PR's status as a pill.
func statusPill(s github.Status) string { return pill(statusTone[s], s.Label()) }

// key is a key on a small keycap, then what it does.
func key(k, what string) string { return keycap.Render(" "+k+" ") + " " + dim.Render(what) }

func fg(c lipgloss.TerminalColor, s string) string {
	return lipgloss.NewStyle().Foreground(c).Render(s)
}

// kv is a detail row: a grey label column, then the value.
func kv(label, value string) string { return dim.Render(utils.Fit(label, 12)) + value }

// rule is a faint horizontal line w cells long.
func rule(w int) string { return faint.Render(strings.Repeat("─", max(w, 0))) }

func usageColor(frac float64) lipgloss.TerminalColor {
	switch {
	case frac >= 0.85:
		return cBad
	case frac >= 0.6:
		return cWarn
	}
	return cGood
}

// bar is a thin meter: the used part in its usage colour on a faint track.
func bar(frac float64, w int) string {
	n := min(max(int(frac*float64(w)+0.5), 0), w)
	return fg(usageColor(frac), strings.Repeat("━", n)) + faint.Render(strings.Repeat("━", w-n))
}

func sparkline(vals []int64, w int) string {
	if len(vals) > w {
		vals = vals[len(vals)-w:]
	}
	var top int64 = 1
	for _, v := range vals {
		top = max(top, v)
	}
	const ticks = "▁▂▃▄▅▆▇█"
	r := []rune(ticks)
	var b strings.Builder
	for _, v := range vals {
		b.WriteRune(r[int(v*int64(len(r)-1)/top)])
	}
	return fg(cAccent, b.String())
}

// selectRow tints the selected row's background and keeps the row's own colours: the tint
// is re-applied after every reset inside the line. Without colour (NO_COLOR) there is no
// tint, and the gutter's ▌ alone marks the row.
func selectRow(line string) string {
	pre, _, _ := strings.Cut(lipgloss.NewStyle().Background(cSelBg).Render(" "), " ")
	if pre == "" {
		return line
	}
	const reset = "\x1b[0m"
	return pre + strings.ReplaceAll(line, reset, reset+pre) + reset
}

// titlePrefix is a conventional-commit prefix such as "feat(auth): ".
var titlePrefix = regexp.MustCompile(`^[a-z]+(\([^)]*\))?!?: `)

// prettyTitle dims a title's type and scope ("Feat | Auth | " or "feat(auth): ") and draws
// the rest, the part that says what the change does, in style.
func prettyTitle(t string, style lipgloss.Style) string {
	cut := 0
	if i := strings.LastIndex(t, " | "); i > 0 {
		cut = i + 3
	} else if loc := titlePrefix.FindStringIndex(t); loc != nil {
		cut = loc[1]
	}
	if cut == 0 || cut == len(t) {
		return style.Render(t)
	}
	return dim.Render(t[:cut]) + style.Render(t[cut:])
}

// panel draws a rounded box of exactly w×h cells with a title in the top border.
func panel(title string, body []string, w, h int, focused bool) string {
	if w < 4 || h < 2 {
		return ""
	}
	var bc lipgloss.TerminalColor = cFaint
	if focused {
		bc = cAccent
	}
	b := lipgloss.NewStyle().Foreground(bc)
	inner := w - 2
	t := ""
	if title != "" {
		t = " " + ansi.Truncate(title, inner-3, "…") + " "
	}
	top := b.Render("╭─") + bold.Render(t) + b.Render(strings.Repeat("─", max(inner-1-ansi.StringWidth(t), 0))+"╮")
	lines := []string{top}
	for i := range h - 2 {
		l := ""
		if i < len(body) {
			l = body[i]
		}
		lines = append(lines, b.Render("│")+utils.Fit(l, inner)+b.Render("│"))
	}
	lines = append(lines, b.Render("╰"+strings.Repeat("─", inner)+"╯"))
	return strings.Join(lines, "\n")
}

// ---- layout ----

const (
	headerH = 2
	footerH = 2
)

func (m model) activityH() int {
	h := 4
	if m.height >= 34 {
		h = 6
	}
	if m.sizes.Activity > 0 {
		h = m.sizes.Activity
	}
	return utils.Clamp(h, 3, m.height-headerH-footerH-8)
}

func (m model) mainH() int { return max(m.height-headerH-footerH-m.activityH(), 6) }

func (m model) wide() bool { return m.width >= 110 }

func (m model) leftW() int {
	if !m.wide() {
		return m.width
	}
	return utils.Clamp(int(float64(m.width)*m.sizes.List), 40, m.width-40)
}

func (m model) rightW() int { return m.width - m.leftW() }

// detailH is the height of the detail panel; the agents and Claude panels get the rest.
func (m model) detailH() int {
	return utils.Clamp(int(float64(m.mainH())*m.sizes.Detail), 4, m.mainH()-4)
}

// agentsW is the width of the agents panel; the Claude panel gets the rest.
func (m model) agentsW() int {
	return utils.Clamp(int(float64(m.rightW())*m.sizes.Agents), 14, m.rightW()-14)
}

// border is a draggable edge between panels.
type border int

const (
	borderNone     border = iota
	borderList            // list | right column
	borderDetail          // detail / agents+Claude
	borderAgents          // agents | Claude
	borderActivity        // everything above / activity
)

// borderAt reports which panel edge (either of its two border cells) is at x, y.
func (m model) borderAt(x, y int) border {
	near := func(v, edge int) bool { return v == edge-1 || v == edge }
	mainTop, mainEnd := headerH, headerH+m.mainH()
	switch {
	case near(y, mainEnd):
		return borderActivity
	case !m.wide() || y < mainTop || y >= mainEnd:
		return borderNone
	case near(x, m.leftW()):
		return borderList
	case x > m.leftW() && near(y, mainTop+m.detailH()):
		return borderDetail
	case y >= mainTop+m.detailH() && near(x, m.leftW()+m.agentsW()):
		return borderAgents
	}
	return borderNone
}

// dragTo moves the dragged border to x, y.
func (m *model) dragTo(x, y int) {
	frac := func(v, total int) float64 { return float64(v) / float64(max(total, 1)) }
	switch m.drag {
	case borderList:
		m.sizes.List = frac(x, m.width)
	case borderDetail:
		m.sizes.Detail = frac(y-headerH, m.mainH())
	case borderAgents:
		m.sizes.Agents = frac(x-m.leftW(), m.rightW())
	case borderActivity:
		m.sizes.Activity = utils.Clamp(m.height-footerH-y, 3, m.height-headerH-footerH-8)
	}
}

// listHeight is the number of item rows the list panel shows (borders and tab bar excluded).
func (m model) listHeight() int { return max(m.mainH()-3, 1) }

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
	top := headerH + 2 // panel border + tab bar
	if x >= m.leftW()-1 || y < top || y >= top+m.listHeight() {
		return 0, false
	}
	i := y - top + m.offset
	if i >= len(m.items()) {
		return 0, false
	}
	return i, true
}

// ---- view ----

func (m model) View() string {
	if m.width == 0 {
		return ""
	}
	mainH := m.mainH()
	left := panel(m.listTitle(), m.listBody(m.leftW()-2), m.leftW(), mainH, m.drag == borderList || m.drag == borderNone)
	body := left
	if m.wide() {
		rw, aw, detailH := m.rightW(), m.agentsW(), m.detailH()
		bottomH := mainH - detailH
		bottom := lipgloss.JoinHorizontal(lipgloss.Top,
			panel(m.agentsTitle(), m.agentsBody(aw-2), aw, bottomH, m.drag == borderAgents),
			panel("Claude · 24h", m.tokensBody(rw-aw-2), rw-aw, bottomH, m.drag == borderAgents))
		detailTitle, detail := m.detail(rw - 2)
		right := lipgloss.JoinVertical(lipgloss.Left, panel(detailTitle, detail, rw, detailH, m.drag == borderList || m.drag == borderDetail), bottom)
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	}
	activity := panel("Activity", m.activityBody(m.width-2), m.width, m.activityH(), m.drag == borderActivity)
	return lipgloss.JoinVertical(lipgloss.Left, m.headerBar(), body, activity, m.footer())
}

// logo is "cutie" in a two-row block font, so the name stands taller than the text around
// it: a terminal can't draw one word in a bigger font size.
var logo = [headerH]string{
	"▄▀▀ █ █ ▀█▀ ▀ ██▀ ✿",
	"▀▄▄ ▀▄█  █  █ █▄▄  ",
}

// headerBar is two rows beside the logo: you and your budgets on the first, what needs
// attention and the machine's load on the second.
func (m model) headerBar() string {
	var budgets []string
	if m.login != "" {
		budgets = append(budgets, dim.Render("@"+m.login))
	}
	if m.rate.Limit > 0 {
		used := 1 - float64(m.rate.Remaining)/float64(m.rate.Limit)
		budgets = append(budgets, "gh "+fg(usageColor(used), fmt.Sprintf("%d left", m.rate.Remaining))+dim.Render(" ↺"+utils.Until(m.rate.ResetAt)))
	}
	for _, l := range m.limits {
		budgets = append(budgets, fmt.Sprintf("%s %s %s %s", l.Window, bar(l.Used, 10), fg(usageColor(l.Used), fmt.Sprintf("%.0f%%", l.Used*100)), dim.Render("↺"+utils.Until(l.ResetsAt))))
	}
	if m.stats != nil {
		budgets = append(budgets, bold.Render(utils.Money(m.stats.Cost))+dim.Render(" 24h"))
	}
	refreshed := "⟳ refreshing"
	if !m.loading && !m.refreshed.IsZero() {
		refreshed = "⟳ " + utils.Ago(m.refreshed)
	}

	var alerts []string
	counts := map[string]int{}
	for _, a := range m.agents {
		counts[a.Status]++
	}
	if n := counts["blocked"]; n > 0 {
		alerts = append(alerts, bad.Bold(true).Render(fmt.Sprintf("▲ %d need you", n)))
	}
	if n := counts["working"]; n > 0 {
		alerts = append(alerts, good.Render(fmt.Sprintf("● %d working", n)))
	}
	if n := len(m.modes); n > 0 {
		alerts = append(alerts, fg(cLavender, fmt.Sprintf("✈ %d on autopilot", n)))
	}
	if n := len(m.queue); n > 0 {
		alerts = append(alerts, warn.Render(fmt.Sprintf("⧗ %d queued", n)))
	}
	if m.paused {
		what := "watchers"
		if len(m.queue) > 0 {
			what = "watchers and queue"
		}
		alerts = append(alerts, warn.Render("⏸ "+what+" paused"))
	}
	if m.latest != "" {
		alerts = append(alerts, good.Bold(true).Render("⬆ "+m.latest+" available · ? shows how"))
	}
	load := ""
	if s := m.sys; s != nil {
		const gib = 1 << 30
		mem := fmt.Sprintf("%.1f/%.0fG", float64(s.MemUsed)/gib, float64(s.MemTotal)/gib)
		load = dim.Render("cpu ") + fg(usageColor(s.CPU), fmt.Sprintf("%.0f%%", s.CPU*100)) +
			dim.Render("  mem ") + fg(usageColor(s.MemFrac()), mem)
	}

	w := m.width - ansi.StringWidth(logo[0]) - 3 // " " before the logo, "  " after it
	row := func(i int, left []string, right string) string {
		return " " + accent.Render(logo[i]) + "  " + utils.Spread(strings.Join(left, "   "), right+" ", w)
	}
	return row(0, budgets, dim.Render(refreshed)) + "\n" + row(1, alerts, load)
}

func (m model) footer() string {
	var line1, keys string
	switch m.mode {
	case inputFilter:
		line1 = accent.Render(" / ") + m.input.View()
		keys = strings.Join([]string{key("enter", "keep the filter"), key("esc", "clear")}, "   ")
	case inputPrompt:
		name := ""
		if w, ok := m.selectedWork(); ok {
			name = w.agent
		}
		line1 = accent.Render(" → "+name+" ") + m.input.View()
		keys = strings.Join([]string{key("enter", "send"), key("esc", "cancel")}, "   ")
	case inputRepo:
		line1, keys = m.pickerFooter()
	default:
		if m.statusErr {
			line1 = bad.Render(" " + m.status)
		} else {
			line1 = dim.Render(" " + m.status)
		}
		keys = m.keyHints()
	}
	return utils.Fit(line1, m.width) + "\n" + utils.Fit(" "+keys, m.width)
}

// keyHints is the footer's second line: the keys that do something on the selected row,
// then the way to all of them.
func (m model) keyHints() string {
	var ks []string
	add := func(k, what string) { ks = append(ks, key(k, what)) }
	it := m.selectedItem()
	switch {
	case m.help:
		add("?", "close help")
	case it == nil:
		add("tab", "next list")
	case it.header:
		if m.collapsed[m.collapseKey(it.repo)] {
			add("space", "unfold")
		} else {
			add("space", "fold")
		}
		add("g", "ungroup")
		add("tab", "next list")
	default:
		wk, _ := it.work()
		_, live := m.byName[wk.agent]
		switch {
		case live:
			add("enter", "jump to agent")
			add("p", "prompt")
			add("x", "close agent")
		case m.inflight[wk.key]:
		case it.issue != nil || it.task != nil || it.pr.Status.Actionable():
			add("enter", "start agent")
		}
		if p := it.pr; p != nil {
			if !p.Mine {
				switch {
				case m.queuePos(p.Key()) > 0:
					add("a", "unqueue")
				case p.Status.Actionable():
					add("a", "queue")
				}
				if m.modeFor(*p) == agents.Autopilot {
					add("m", "copilot")
				} else {
					add("m", "autopilot")
				}
			}
			if _, ok := m.watches[p.Key()]; ok {
				add("w", "unwatch")
			} else {
				add("w", "watch")
			}
		}
		add("o", "open")
	}
	add("/", "filter")
	if !m.help {
		add("?", "all keys")
	}
	add("q", "quit")
	return strings.Join(ks, "   ")
}

// ---- list ----

func (m model) listTitle() string {
	t := fmt.Sprintf("PRs · sort %s", m.sort)
	if m.tab == tabIssues {
		t = "Issues assigned to you · sort " + m.sort.String()
	}
	if src, ok := tabSource(m.tab); ok {
		t = src.Name() + " tasks assigned to you · sort " + m.sort.String()
	}
	if m.groupByUser() {
		t += " · by author"
	} else if m.grouped && m.tab == tabClickUp {
		t += " · by list"
	} else if m.grouped && m.tab == tabLinear {
		t += " · by team"
	} else if m.grouped {
		t += " · by repo"
	}
	if m.filter != "" {
		t += " · filter “" + m.filter + "”"
	}
	return t
}

func (m model) listBody(w int) []string {
	tab := func(label string, n int, on bool) string {
		s := fmt.Sprintf("%s %d", label, n)
		if on {
			return " " + accent.Underline(true).Render(s) + " "
		}
		return " " + dim.Render(s) + " "
	}
	countNeed := func(prs []github.PR) int {
		n := 0
		for _, p := range prs {
			if p.Status.Actionable() && !(m.hideBots && p.IsBot) {
				n++
			}
		}
		return n
	}
	labels := map[int]string{tabMine: "Mine", tabReview: "Review", tabIssues: "Issues", tabClickUp: "ClickUp", tabLinear: "Linear"}
	counts := map[int]int{tabMine: len(m.mine), tabReview: len(m.review), tabIssues: len(m.issues),
		tabClickUp: len(m.tasks[tracker.ClickUp]), tabLinear: len(m.tasks[tracker.Linear])}
	var ts []string
	for _, t := range m.tabs() {
		ts = append(ts, tab(labels[t], counts[t], m.tab == t))
	}
	tabs := strings.Join(ts, " ")
	var notes []string
	if n := countNeed(m.mine); n > 0 {
		notes = append(notes, bad.Render(fmt.Sprintf("%d need you", n)))
	}
	if n := countNeed(m.review); n > 0 {
		notes = append(notes, fg(cLavender, fmt.Sprintf("%d to review", n)))
	}
	if h := m.hiddenCount(); h > 0 {
		notes = append(notes, dim.Render(fmt.Sprintf("%d hidden", h)))
	}
	lines := []string{utils.Spread(tabs, strings.Join(notes, dim.Render(" · ")), w)}

	its := m.items()
	if len(its) == 0 {
		if src, ok := tabSource(m.tab); ok && m.filter == "" {
			return append(lines, m.tasksEmpty(src))
		}
		msg := "nothing here"
		if m.refreshed.IsZero() {
			msg = "loading from GitHub…"
		}
		return append(lines, dim.Render("  "+msg))
	}
	end := min(m.offset+m.listHeight(), len(its))
	for i := m.offset; i < end; i++ {
		lines = append(lines, m.renderItem(its[i], i == m.cursor, w))
	}
	return lines
}

// renderItem draws a list row behind a one-cell gutter, which holds the accent bar on the
// selected row.
func (m model) renderItem(it item, selected bool, w int) string {
	var line string
	switch {
	case it.header:
		line = m.renderHeader(it, w-1)
	case it.issue != nil:
		line = m.renderIssue(*it.issue, w-1)
	case it.task != nil:
		line = m.renderTask(*it.task, w-1)
	default:
		line = m.renderPR(*it.pr, it.depth, w-1)
	}
	if !selected {
		return " " + line
	}
	return selectRow(fg(cAccent, "▌") + line)
}

// renderHeader is a group row: the repo (or @author), its count, then a faint rule.
func (m model) renderHeader(it item, w int) string {
	arrow := "▾"
	if m.collapsed[m.collapseKey(it.repo)] {
		arrow = "▸"
	}
	head := accent.Render(arrow+" "+it.repo) + dim.Render(fmt.Sprintf("  %d ", it.count))
	return utils.Fit(head+rule(w-ansi.StringWidth(head)), w)
}

func (m model) renderPR(p github.PR, depth, w int) string {
	watch := " "
	if _, ok := m.watches[p.Key()]; ok {
		watch = fg(cSky, "◉")
	}
	ci := map[string]string{"SUCCESS": good.Render("✓"), "FAILURE": bad.Render("✗"), "ERROR": bad.Render("✗"), "PENDING": warn.Render("•"), "EXPECTED": warn.Render("•")}[p.CI]
	if ci == "" {
		ci = " "
	}
	ref := fmt.Sprintf("#%d", p.Number)
	if !m.grouped || m.groupByUser() {
		ref = p.RepoName + " " + ref
	}
	indent := ""
	if depth > 0 {
		indent = strings.Repeat("  ", depth-1) + dim.Render("└ ")
	}

	right := m.agentCell(prWork(p))
	if !p.Mine {
		right = append(right, m.modeMark(p))
	}
	if pos := m.queuePos(p.Key()); pos > 0 {
		right = append(right, warn.Render(fmt.Sprintf("⧗ queue %d", pos)))
	}
	if n := p.Open(); n > 0 {
		right = append(right, bad.Render(fmt.Sprintf("%d open", n)))
	}
	if n := p.Unresolved() - p.Open(); n > 0 {
		right = append(right, dim.Render(fmt.Sprintf("%d on reviewer", n)))
	}
	if !p.Mine {
		right = append(right, dim.Render("@"+p.Author))
	}
	if wait := utils.Ago(p.LastCommit); wait != "" {
		right = append(right, waitStyle(time.Since(p.LastCommit)).Render(wait))
	}

	left := fmt.Sprintf("%s %s %s %s%s %s", watch, utils.Fit(statusPill(p.Status), pillW), ci, indent, bold.Render(ref), prettyTitle(p.Title, plain))
	return utils.Spread(left, strings.Join(right, "  "), w)
}

// agentCell is a row's agent status (with cost) or "starting", if any.
func (m model) agentCell(wk work) []string {
	if a, ok := m.byName[wk.agent]; ok {
		cell := "● " + a.Status
		if c := utils.Money(a.Cost); c != "" {
			cell += " " + c
		}
		return []string{fg(agentColor[a.Status], cell)}
	}
	if m.inflight[wk.key] {
		return []string{dim.Render("◌ starting")}
	}
	return nil
}

func (m model) renderIssue(i github.Issue, w int) string {
	ref := fmt.Sprintf("#%d", i.Number)
	if !m.grouped {
		ref = i.RepoName + " " + ref
	}
	right := m.agentCell(issueWork(i))
	if len(i.Linked) > 0 {
		var prs []string
		for _, lp := range i.Linked {
			prs = append(prs, fg(linkedColor(lp), linkedRef(i, lp)))
		}
		right = append(right, "→ "+strings.Join(prs, " "))
	}
	if len(i.Labels) > 0 {
		right = append(right, fg(cLavender, strings.Join(i.Labels, ",")))
	}
	if i.Comments > 0 {
		right = append(right, dim.Render(fmt.Sprintf("💬%d", i.Comments)))
	}
	right = append(right, dim.Render("@"+i.Author), waitStyle(time.Since(i.UpdatedAt)).Render(utils.Ago(i.UpdatedAt)))

	left := fmt.Sprintf("  %s %s %s", utils.Fit(pill(toneSky, "issue"), pillW), bold.Render(ref), prettyTitle(i.Title, plain))
	return utils.Spread(left, strings.Join(right, "  "), w)
}

// linkedRef is "#N", with the repo when the PR lives in another repo than the issue.
func linkedRef(i github.Issue, lp github.LinkedPR) string {
	if lp.Repo != i.Repo {
		return fmt.Sprintf("%s#%d", lp.Repo[strings.LastIndex(lp.Repo, "/")+1:], lp.Number)
	}
	return fmt.Sprintf("#%d", lp.Number)
}

// linkedColor: merged green, draft dim, open sky.
func linkedColor(lp github.LinkedPR) lipgloss.TerminalColor {
	switch {
	case lp.State == "MERGED":
		return cGood
	case lp.IsDraft:
		return cDim
	}
	return cSky
}

// linkedLines lists the issue's linked PRs, with cutie's status for the ones in your list.
func (m model) linkedLines(i github.Issue) []string {
	if len(i.Linked) == 0 {
		return nil
	}
	known := map[string]github.PR{}
	for _, p := range m.allPRs() {
		known[p.Key()] = p
	}
	var l []string
	for _, lp := range i.Linked {
		state := strings.ToLower(lp.State)
		if lp.IsDraft && lp.State == "OPEN" {
			state = "draft"
		}
		line := fg(linkedColor(lp), linkedRef(i, lp)) + " " + dim.Render(state)
		if p, ok := known[fmt.Sprintf("%s#%d", lp.Repo, lp.Number)]; ok {
			line = fg(linkedColor(lp), linkedRef(i, lp)) + " " + prettyTitle(p.Title, plain) + " " + statusPill(p.Status)
		}
		label := ""
		if len(l) == 0 {
			label = "linked PRs"
		}
		l = append(l, kv(label, line))
	}
	return l
}

// waitStyle warms with time since the last push: grey when fresh, amber after a day, bold
// amber after three. Red stays for what needs you now.
func waitStyle(d time.Duration) lipgloss.Style {
	switch {
	case d >= 3*24*time.Hour:
		return warn.Bold(true)
	case d >= 24*time.Hour:
		return warn
	}
	return dim
}

// ---- detail ----

func (m model) detail(w int) (string, []string) {
	if m.help {
		if m.latest != "" {
			update := []string{good.Bold(true).Render("⬆ cutie " + m.latest + " is out"), "  " + updateHint(m.cfg.ReleaseBuild), ""}
			return "Help", append(update, helpLines()...)
		}
		return "Help", helpLines()
	}
	it := m.selectedItem()
	if it == nil {
		return "Detail", []string{dim.Render("select a PR, issue or task")}
	}
	if it.header {
		if m.tab == tabIssues {
			return it.repo, []string{kv("assigned", fmt.Sprintf("%d issue(s)", it.count))}
		}
		if _, ok := tabSource(m.tab); ok {
			return it.repo, m.taskGroupDetail(*it)
		}
		return it.repo, m.repoSummary(it.repo)
	}
	if it.issue != nil {
		return m.issueDetail(*it.issue, w)
	}
	if it.task != nil {
		return m.taskDetail(*it.task, w)
	}
	p := *it.pr
	var l []string
	add := func(s ...string) { l = append(l, s...) }

	add(prettyTitle(p.Title, bold))
	add(dim.Render(fmt.Sprintf("%s → %s · @%s · updated %s ago", p.Branch, p.Base, p.Author, utils.Ago(p.UpdatedAt))))
	add(rule(w))
	state := statusPill(p.Status)
	if p.Decision != "" {
		state += dim.Render(" " + strings.ToLower(strings.ReplaceAll(p.Decision, "_", " ")))
	}
	add(kv("status", state))
	if !p.LastCommit.IsZero() {
		add(kv("pushed", waitStyle(time.Since(p.LastCommit)).Render(utils.Ago(p.LastCommit)+" ago")))
	}

	var pass, fail, pend int
	var failed []string
	for _, c := range p.Checks {
		switch c.State {
		case github.CheckPass:
			pass++
		case github.CheckFail:
			fail++
			failed = append(failed, c.Name)
		case github.CheckPending:
			pend++
		}
	}
	if len(p.Checks) > 0 {
		cl := good.Render(fmt.Sprintf("✓ %d", pass))
		if fail > 0 {
			cl += "  " + bad.Render(fmt.Sprintf("✗ %d", fail))
		}
		if pend > 0 {
			cl += "  " + warn.Render(fmt.Sprintf("• %d", pend))
		}
		if len(failed) > 0 {
			cl += dim.Render("  " + strings.Join(failed, ", "))
		}
		add(kv("checks", cl))
	}

	if len(p.Reviewers) > 0 {
		var rs []string
		for _, r := range p.Reviewers {
			mark := map[string]string{"APPROVED": good.Render("✓"), "CHANGES_REQUESTED": bad.Render("✗"), "COMMENTED": dim.Render("💬"), "REQUESTED": warn.Render("⏳"), "DISMISSED": dim.Render("–")}[r.State]
			rs = append(rs, r.Login+" "+mark)
		}
		add(kv("reviewers", strings.Join(rs, dim.Render(" · "))))
	}

	what := ""
	if p.Status.Actionable() {
		what = "a reviewer"
		if p.Mine {
			what = "an orchestrator"
		}
	}
	if !p.Mine {
		add(kv("mode", m.modeMark(p)+dim.Render(" · m switches, also mid-review")))
		if m.modeFor(p) == agents.Autopilot {
			add(kv("", dim.Render("posts the review with a verdict and opens follow-up issues by itself")))
		} else {
			add(kv("", dim.Render("drafts the review, verdict and follow-up issues, then waits for your OK")))
		}
	}
	if _, ok := m.watches[p.Key()]; ok {
		trigger := "new review feedback"
		if !p.Mine {
			trigger = "a re-request"
		}
		add(kv("watching", fg(cSky, "◉ for "+trigger)))
	}
	if pos := m.queuePos(p.Key()); pos > 0 {
		add(kv("queue", warn.Render(fmt.Sprintf("⧗ %d of %d", pos, len(m.queue)))))
	}
	add(m.agentLines(prWork(p), what)...)

	// Threads go last: they can be long, and the panel cuts what does not fit.
	if n := p.Unresolved(); n > 0 {
		head := fmt.Sprintf("Unresolved threads (%d)", n)
		if r := n - p.Open(); r > 0 {
			head += fmt.Sprintf(" · %d waiting on the reviewer (replied or re-requested)", r)
		}
		add("", rule(w), bold.Render(head))
		for _, t := range p.Threads {
			loc := t.Path
			if t.Line > 0 {
				loc = fmt.Sprintf("%s:%d", t.Path, t.Line)
			}
			mark := bad.Render("● ")
			if t.OnReviewer {
				mark = dim.Render("↩ ")
			}
			add(mark + warn.Render(t.Author) + dim.Render(" · ") + loc)
			body := strings.Join(strings.Fields(t.Body), " ")
			add(dim.Render("  “" + ansi.Truncate(body, max(w-6, 10), "…") + "”"))
		}
	}
	return fmt.Sprintf("%s #%d", p.RepoName, p.Number), l
}

// agentLines is the detail pane's agent row: the live agent with its latest output,
// "starting", or how to start one (as `what`, empty when there is nothing to do).
func (m model) agentLines(wk work, what string) []string {
	if a, ok := m.byName[wk.agent]; ok {
		head := wk.agent + " " + fg(agentColor[a.Status], "● "+a.Status)
		if c := utils.Money(a.Cost); c != "" {
			head += dim.Render(" · ") + c
		}
		l := []string{kv("agent", head)}
		if m.tailFor == wk.agent {
			for _, t := range m.tail {
				l = append(l, kv("", dim.Render("› "+t)))
			}
		}
		return l
	}
	if m.inflight[wk.key] {
		return []string{kv("agent", dim.Render(wk.agent+" starting…"))}
	}
	if what != "" {
		return []string{kv("agent", key("enter", "starts "+what+" as "+wk.agent))}
	}
	return nil
}

func (m model) issueDetail(i github.Issue, w int) (string, []string) {
	l := []string{
		prettyTitle(i.Title, bold),
		dim.Render(fmt.Sprintf("@%s · opened %s ago · updated %s ago", i.Author, utils.Ago(i.CreatedAt), utils.Ago(i.UpdatedAt))),
		rule(w),
	}
	if len(i.Labels) > 0 {
		l = append(l, kv("labels", fg(cLavender, strings.Join(i.Labels, " · "))))
	}
	l = append(l, kv("comments", fmt.Sprint(i.Comments)))
	l = append(l, m.linkedLines(i)...)
	l = append(l, m.agentLines(issueWork(i), "an agent on the issue")...)

	// The body goes last: it can be long, and the panel cuts what does not fit.
	if body := strings.TrimSpace(strings.ReplaceAll(i.Body, "\r", "")); body != "" {
		l = append(l, "", rule(w), bold.Render("Description"))
		for _, line := range strings.Split(ansi.Wrap(body, max(w-2, 10), ""), "\n") {
			l = append(l, dim.Render(line))
		}
	}
	return fmt.Sprintf("%s #%d", i.RepoName, i.Number), l
}

func (m model) repoSummary(repo string) []string {
	counts := map[github.Status]int{}
	var cost float64
	for _, p := range m.visiblePRs() {
		if m.groupKey(p) != repo {
			continue
		}
		counts[p.Status]++
		if _, a, ok := m.agentFor(p); ok && a.Cost > 0 {
			cost += a.Cost
		}
	}
	var l []string
	for _, s := range []github.Status{github.StatusNeedsWork, github.StatusReRequested, github.StatusToReview, github.StatusInReview, github.StatusApproved, github.StatusReviewedUpdated, github.StatusReviewed, github.StatusDraft} {
		if counts[s] > 0 {
			l = append(l, utils.Fit(statusPill(s), pillW)+" "+bold.Render(fmt.Sprint(counts[s])))
		}
	}
	if cost > 0 {
		l = append(l, "", kv("agents cost", utils.Money(cost)))
	}
	return l
}

func helpLines() []string {
	rows := [][2]string{
		{"↑↓ j k, wheel", "move"},
		{"click", "select; click again = enter"},
		{"click an agent", "in the Agents panel: jump to its pane"},
		{"enter", "jump to the row's agent, or start one (a task asks which repo unless CUTIE_REPO_MAP has it)"},
		{"p", "send a prompt to the row's agent"},
		{"x x", "close the row's agent pane (asks first)"},
		{"w", "watch a PR: wake the agent on new feedback / a re-request"},
		{"a", "queue a review: agents review one PR at a time (again to unqueue)"},
		{"m", "review mode of the PR: copilot waits for your OK, autopilot posts, approves / requests changes and opens follow-up issues (works mid-review)"},
		{"o", "open the PR, issue or task in the browser"},
		{"tab, 1–5", "Mine / Review, then Issues / ClickUp / Linear as CUTIE_TRACKERS turns them on"},
		{"/", "filter by text (esc clears)"},
		{"s", "sort: urgent → updated → waiting"},
		{"g", "group on/off"},
		{"u", "review tab: group by author / by repo"},
		{"space", "fold or unfold a repo"},
		{"b / d", "hide or show bots / drafts"},
		{"r", "refresh now"},
		{"R", "force: refresh and run watchers now"},
		{"drag a border", "resize panels (saved)"},
		{"=", "reset panel sizes"},
		{"? / esc", "close help"},
	}
	var l []string
	for _, r := range rows {
		l = append(l, accent.Render(utils.Fit(r[0], 15))+r[1])
	}
	return append(l, "", dim.Render("Watchers pause when the 5h Claude window passes CUTIE_GUARD (default 85%)."))
}

// ---- agents & tokens ----

func (m model) agentsTitle() string {
	t := fmt.Sprintf("Agents · %d", len(m.agents))
	total := 0.0
	for _, a := range m.agents {
		if a.Cost > 0 {
			total += a.Cost
		}
	}
	if c := utils.Money(total); c != "" {
		t += " · " + c
	}
	if n := len(m.queue); n > 0 {
		t += fmt.Sprintf(" · ⧗ %d queued", n)
	}
	return t
}

// queueShown caps the review queue lines in the Agents panel, so the agents stay visible.
const queueShown = 5

// queueLines lists the review queue in order, with what it waits on.
func (m model) queueLines(w int) []string {
	if len(m.queue) == 0 {
		return nil
	}
	hold := m.queueHold()
	if hold == "" {
		hold = "starting the next one"
	}
	l := []string{utils.Spread(warn.Render("⧗ Review queue"), dim.Render(hold), w)}
	byKey := map[string]github.PR{}
	for _, p := range m.review {
		byKey[p.Key()] = p
	}
	for i, key := range m.queue[:min(len(m.queue), queueShown)] {
		p, ok := byKey[key]
		if !ok {
			l = append(l, dim.Render(fmt.Sprintf("%d %s (not open)", i+1, key)))
			continue
		}
		left := fmt.Sprintf("%s %s %s", dim.Render(fmt.Sprint(i+1)), bold.Render(ref(p)), prettyTitle(p.Title, plain))
		l = append(l, utils.Spread(left, m.modeMark(p)+" "+statusPill(p.Status), w))
	}
	if more := len(m.queue) - queueShown; more > 0 {
		l = append(l, dim.Render(fmt.Sprintf("… %d more", more)))
	}
	return append(l, "")
}

// modeMark is a review PR's mode as a short coloured tag.
func (m model) modeMark(p github.PR) string {
	if m.modeFor(p) == agents.Autopilot {
		return fg(cLavender, "✈ auto")
	}
	return dim.Render("✋ co")
}

// sortedAgents lists the agents as the Agents panel shows them: blocked first, then
// working, idle and done.
func (m model) sortedAgents() []herdr.Agent {
	rank := map[string]int{"blocked": 0, "working": 1, "idle": 2, "done": 3}
	as := append([]herdr.Agent(nil), m.agents...)
	sort.SliceStable(as, func(i, j int) bool {
		ri, ok := rank[as[i].Status]
		if !ok {
			ri = 4
		}
		rj, ok := rank[as[j].Status]
		if !ok {
			rj = 4
		}
		return ri < rj
	})
	return as
}

func (m model) agentsBody(w int) []string {
	as := m.sortedAgents()
	l := m.queueLines(w)
	if len(as) == 0 {
		return append(l, dim.Render("no agents running"))
	}
	var rows []string
	for _, a := range as {
		label := a.Label()
		if a.Name == "" {
			label = dim.Render(label)
		}
		rows = append(rows, utils.Spread(fg(agentColor[a.Status], "●")+" "+label, dim.Render(utils.Money(a.Cost)), w))
	}
	// agentAt counts on this one line between the queue and the agent rows.
	l = append(l, dim.Render("click a row to jump"))
	return append(l, rows...)
}

// agentAt is the agent whose row in the Agents panel is at x, y.
func (m model) agentAt(x, y int) (herdr.Agent, bool) {
	if !m.wide() {
		return herdr.Agent{}, false
	}
	left, top, bottom := m.leftW(), headerH+m.detailH(), headerH+m.mainH()-1 // panel border rows
	if x <= left || x >= left+m.agentsW()-1 || y <= top || y >= bottom {
		return herdr.Agent{}, false
	}
	i := y - top - 1 - len(m.queueLines(0)) - 1 // queue lines, then the "click a row" line
	as := m.sortedAgents()
	if i < 0 || i >= len(as) {
		return herdr.Agent{}, false
	}
	return as[i], true
}

func (m model) tokensBody(w int) []string {
	if !m.cfg.HasOmp {
		return []string{dim.Render("Claude usage and agent costs come from omp,"), dim.Render("which is not installed.")}
	}
	var l []string
	bw := max(w-20, 6)
	for _, lim := range m.limits {
		l = append(l, fmt.Sprintf("%-3s%s %s %s", lim.Window, bar(lim.Used, bw), fg(usageColor(lim.Used), fmt.Sprintf("%3.0f%%", lim.Used*100)), dim.Render("↺"+utils.Until(lim.ResetsAt))))
	}
	if len(m.limits) == 0 {
		l = append(l, dim.Render("plan limits loading…"))
	}
	if m.paused {
		l = append(l, bad.Render(fmt.Sprintf("⏸ watchers paused (5h ≥ %.0f%%)", m.cfg.Guard*100)))
	} else {
		next := "next check soon"
		if !m.watchedAt.IsZero() {
			next = "next check in " + utils.Duration(time.Until(m.watchedAt.Add(m.cfg.WatchGap)))
		}
		l = append(l, dim.Render(fmt.Sprintf("watchers: %s · pause at 5h ≥ %.0f%%", next, m.cfg.Guard*100)))
	}
	s := m.stats
	if s == nil {
		return append(l, "", dim.Render("omp stats loading…"))
	}
	l = append(l, "", bold.Render(utils.Money(s.Cost))+dim.Render(" · "+utils.Tokens(s.Tokens)+" tokens"))
	l = append(l, sparkline(s.HourlyTokens, w))
	l = append(l, utils.Spread(dim.Render("-24h"), dim.Render("now"), min(w, len(s.HourlyTokens))))
	if s.Cost > 0 {
		var ms []string
		for _, sh := range s.Models {
			if pct := sh.Cost / s.Cost * 100; pct >= 1 {
				ms = append(ms, fmt.Sprintf("%s %.0f%%", strings.SplitN(sh.Name, "-", 2)[0], pct))
			}
		}
		l = append(l, dim.Render(strings.Join(ms, " · ")))
	}
	for i, f := range s.Folders {
		if i == 3 {
			break
		}
		l = append(l, utils.Spread(dim.Render(f.Name), utils.Money(f.Cost), w))
	}
	return l
}

// ---- activity ----

func (m model) activityBody(w int) []string {
	if len(m.events) == 0 {
		return []string{dim.Render("quiet so far: new feedback, CI changes, pushes and agent finishes show up here")}
	}
	var l []string
	for _, e := range m.events {
		c := cDim
		switch e.Kind {
		case EventGood:
			c = cGood
		case EventBad:
			c = cBad
		}
		l = append(l, dim.Render(utils.Fit(utils.Ago(e.At), 4))+fg(c, e.Text))
	}
	return l
}
