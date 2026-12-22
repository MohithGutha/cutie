package ui

import (
	"fmt"
	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
	"github.com/rohansharmasitoula/cutie/internal/usage"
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

// ---- view ----

func (m model) View() string {
	if m.width == 0 {
		return ""
	}
	p := m.panels()
	body := panel(m.listTitle(), m.listBody(p.list.w-2), p.list.w, p.list.h, m.drag == borderList || m.drag == borderNone && m.agentSel == "")
	if m.wide() || m.covered() {
		title, lines := m.panelDetail(p.detail.w - 2)
		if len(lines) > p.detail.h-2 {
			title += " · [ ] scroll"
		}
		detail := panel(title, m.scrolledDetail(lines, p.detail.h-2), p.detail.w, p.detail.h, m.covered() || m.drag == borderList || m.drag == borderDetail)
		if m.covered() {
			body = detail
		} else {
			body = lipgloss.JoinVertical(lipgloss.Left, body, lipgloss.JoinHorizontal(lipgloss.Top, detail,
				panel(m.agentsTitle(), m.agentsBody(p.agents.w - 2)[m.agentsScroll():], p.agents.w, p.agents.h, m.drag != borderNone || m.agentSel != ""),
				panel("Usage", m.tokensBody(p.usage.w-2), p.usage.w, p.usage.h, m.drag == borderList || m.drag == borderAgents)))
		}
	}
	return lipgloss.JoinVertical(lipgloss.Left, m.headerBar(), body, m.footer())
}

// logo is "cutie" in a two-row block font, so the name stands taller than the text around
// it: a terminal can't draw one word in a bigger font size.
var logo = [headerH]string{
	"▄▀▀ █ █ ▀█▀ ▀ ██▀ ✿",
	"▀▄▄ ▀▄█  █  █ █▄▄  ",
}

// logoLine moves a pale highlight across whole letters without shifting the wordmark.
func (m model) logoLine(row string) string {
	if m.cfg.NoAnimation {
		return accent.Render(row)
	}
	spans := [...]struct{ start, end int }{{0, 3}, {4, 7}, {8, 11}, {12, 13}, {14, 17}}
	span := spans[m.logoFrame%len(spans)]
	runes := []rune(row)
	highlight := lipgloss.NewStyle().Foreground(cText).Bold(true)
	return accent.Render(string(runes[:span.start])) +
		highlight.Render(string(runes[span.start:span.end])) +
		accent.Render(string(runes[span.end:]))
}

// headerBar is two rows beside the logo: you and your budgets on the first, what needs
// attention and the machine's load on the second.
func (m model) headerBar() string {
	logoRows := logo
	if !m.cfg.NoAnimation {
		flower := "✿"
		switch {
		case m.loading || time.Now().Before(m.flowerPulseUntil):
			flower = "✽"
		case m.flowerFrame:
			flower = "❀"
		}
		logoRows[0] = strings.Replace(logoRows[0], "✿", flower, 1)
	}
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
		budgets = append(budgets, bold.Render(amount(m.stats.Cost, m.stats.Tokens))+dim.Render(" 24h"))
	}
	refreshed := "⟳ refreshing"
	switch {
	case m.onlySavedPRs() && m.loading:
		refreshed = "saved " + utils.Ago(m.savedAt) + " ago · ⟳ refreshing"
	case m.onlySavedPRs():
		refreshed = "saved " + utils.Ago(m.savedAt) + " ago"
	case !m.loading && !m.refreshed.IsZero():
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
	if n := len(m.modes); n > 0 && m.cfg.Autopilot {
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
		alerts = append(alerts, good.Bold(true).Render("⬆ upstream "+m.latest+" · ? shows how"))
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
		return " " + m.logoLine(logoRows[i]) + "  " + utils.Spread(strings.Join(left, "   "), right+" ", w)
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
		switch {
		case m.approvePrompt != nil:
			if m.cfg.Demo {
				line1 = warn.Render(" Demo: V simulates approval · esc cancels")
			} else {
				line1 = warn.Render(" Confirm approval for " + m.approvePrompt.key + " · V posts to GitHub · esc cancels")
			}
		case m.confirmClone != "":
			line1 = warn.Render(" No clone for " + m.confirmClone + ". Press enter again to start a clone agent; any other key cancels.")
		case m.pendingURL != "":
			line1 = warn.Render(" Linked pull request is not in your lists. Press o to open it on GitHub.")
		case m.connectionWarning() != "":
			line1 = bad.Render(" " + m.connectionWarning())
		case len(m.queue) > 0 && m.queueMissing == m.queue[0]:
			line1 = warn.Render(" Review queue paused: click to open the review and confirm cloning")
		case m.statusErr:
			line1 = bad.Render(" " + m.status)
		case time.Now().Before(m.approvalNoticeUntil):
			line1 = good.Render(" " + m.approvalNotice + " · click to open")
		case time.Since(m.statusAt) < 6*time.Second:
			if len(m.events) > 0 && m.status == m.events[0].Text && (m.events[0].Key != "" || m.events[0].Agent != "") {
				line1 = dim.Render(" " + m.status + " · click to open")
			} else {
				line1 = dim.Render(" " + m.status)
			}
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
	if m.approvePrompt != nil {
		return strings.Join([]string{key("V", "confirm approval"), key("esc", "cancel")}, "   ")
	}
	if m.history {
		return strings.Join([]string{key("enter", "open event"), key("H", "close history"), key("q", "quit")}, "   ")
	}
	if m.linkMode {
		return strings.Join([]string{key("enter", "open linked PR"), key("o", "open offered link"), key("esc", "close"), key("q", "quit")}, "   ")
	}
	if m.usageView {
		return strings.Join([]string{key("U", "close usage"), key("[", "scroll up"), key("]", "scroll down"), key("q", "quit")}, "   ")
	}
	if _, _, ok := m.selectedAgent(); ok {
		return strings.Join([]string{key("enter", "jump to agent"), key("x", "close agent"), key("esc", "back to the list"), key("?", "all keys"), key("q", "quit")}, "   ")
	}
	if !m.wide() {
		add("D", "details")
	}
	add("A", "actions")
	add("H", "history")
	add("U", "usage")
	it := m.selectedItem()
	if it != nil && it.pr != nil && !it.pr.Mine && !it.pr.IsDraft {
		add("V", "approve PR")
	}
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
				switch {
				case !m.cfg.Autopilot: // reviews.autopilot off: every review is copilot
				case m.modeFor(*p) == agents.Autopilot:
					add("m", "copilot")
				default:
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
	if it != nil && it.issue != nil && len(it.issue.Linked) > 0 {
		add("L", "linked PRs")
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
		if m.refreshed.IsZero() && m.savedAt.IsZero() {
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
		line = m.renderIssue(*it.issue, it.label, w-1)
	case it.task != nil:
		line = m.renderTask(it, w-1)
	default:
		line = m.renderPR(*it.pr, it.label, it.depth, w-1)
	}
	if !selected {
		return " " + line
	}
	bar := fg(cAccent, "▌")
	if m.agentSel != "" { // the keys act on the Agents panel
		bar = dim.Render("▌")
	}
	return selectRow(bar + line)
}

// renderHeader is a group row: the repo's label (or @author), its count, then a faint rule.
func (m model) renderHeader(it item, w int) string {
	arrow := "▾"
	if m.collapsed[m.collapseKey(it.repo)] {
		arrow = "▸"
	}
	label := it.label
	if m.groupByUser() && m.priorityAuthor(strings.TrimPrefix(it.repo, "@")) { // rows leave the author to the header
		label = "★ " + label
	}
	head := accent.Render(arrow+" "+label) + dim.Render(fmt.Sprintf("  %d ", it.count))
	return utils.Fit(head+rule(w-ansi.StringWidth(head)), w)
}

func (m model) renderPR(p github.PR, label string, depth, w int) string {
	watch := " "
	if _, ok := m.watches[p.Key()]; ok {
		watch = fg(cSky, "◉")
	}
	ci := map[string]string{"SUCCESS": good.Render("✓"), "FAILURE": bad.Render("✗"), "ERROR": bad.Render("✗"), "PENDING": warn.Render("•"), "EXPECTED": warn.Render("•")}[p.CI]
	if ci == "" {
		ci = " "
	}
	ref := fmt.Sprintf("#%d", p.Number)
	if m.groupByUser() || !m.grouped { // otherwise the repo header names the repo
		ref = label + " " + ref
	}
	indent := ""
	if depth > 0 {
		indent = strings.Repeat("  ", depth-1) + dim.Render("└ ")
	}

	right := m.agentCell(prWork(p))
	if !p.Mine {
		if a, ok := m.byName[prWork(p).agent]; ok && a.Status == "working" {
			right = []string{accent.Render(m.reviewActivity())}
		}
	}
	responded, total := 0, 0
	complete := p.ReviewersComplete
	if r := m.readiness; r != nil && r.Repo == p.Repo && r.Number == p.Number && r.HeadOID == p.HeadOID {
		complete = r.ReviewersAvail.Complete
		if complete {
			responded, total = reviewProgress(*r)
		}
	} else if complete {
		responded, total = listReviewProgress(p)
	}
	if complete && total > 0 {
		right = append(right, fmt.Sprintf("resp %s %d/%d", countBar(responded, total, 4), responded, total))
	}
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
	if !p.Mine && !m.groupByUser() { // the group header already names the author
		right = append(right, m.author(p))
	}
	if wait := utils.Ago(p.LastCommit); wait != "" {
		right = append(right, waitStyle(time.Since(p.LastCommit)).Render(wait))
	}

	left := fmt.Sprintf("%s %s %s %s%s %s", watch, utils.Fit(statusPill(p.Status), pillW), ci, indent, bold.Render(ref), prettyTitle(p.Title, plain))
	return utils.Spread(left, strings.Join(right, "  "), w)
}
func agentState(status string) string {
	switch status {
	case "blocked":
		return "waiting for you"
	case "working":
		return "working"
	case "done":
		return "finished"
	case "idle":
		return "idle"
	default:
		return "status unavailable"
	}
}

// agentCell is a row's agent status (with cost) or "starting", if any.
func (m model) agentCell(wk work) []string {
	if a, ok := m.byName[wk.agent]; ok {
		cell := "● " + agentState(a.Status)
		if c := agentUsage(a); c != "" {
			cell += " " + c
		}
		return []string{fg(agentColor[a.Status], cell)}
	}
	if m.inflight[wk.key] {
		return []string{dim.Render("◌ starting")}
	}
	return nil
}

func (m model) renderIssue(i github.Issue, label string, w int) string {
	ref := fmt.Sprintf("#%d", i.Number)
	if !m.grouped {
		ref = label + " " + ref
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
			update := []string{good.Bold(true).Render("⬆ upstream cutie " + m.latest + " is out: merge it into the fork"), "  " + mergeHint,
				"  " + addUpstreamWhen, "  " + addUpstream, ""}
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
	return m.readinessDetail(*it.pr, w)
}

// agentLines is the detail pane's agent row: the live agent with its latest output,
// "starting", or how to start one (as `what`, empty when there is nothing to do).
func (m model) agentLines(wk work, what string) []string {
	if a, ok := m.byName[wk.agent]; ok {
		head := fg(agentColor[a.Status], "● "+agentState(a.Status)) + " · " + wk.agent
		if c := agentUsage(a); c != "" {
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
	return fmt.Sprintf("%s #%d", i.Repo, i.Number), l
}

func (m model) repoSummary(repo string) []string {
	counts := map[github.Status]int{}
	var used total
	for _, p := range m.visiblePRs() {
		if m.groupKey(p) != repo {
			continue
		}
		counts[p.Status]++
		if _, a, ok := m.agentFor(p); ok {
			used.add(a)
		}
	}
	var l []string
	for _, s := range []github.Status{github.StatusNeedsWork, github.StatusReRequested, github.StatusToReview, github.StatusInReview, github.StatusApproved, github.StatusReviewedUpdated, github.StatusReviewed, github.StatusDraft} {
		if counts[s] > 0 {
			l = append(l, utils.Fit(statusPill(s), pillW)+" "+bold.Render(fmt.Sprint(counts[s])))
		}
	}
	if !used.zero() {
		l = append(l, "", kv("agents used", used.String()))
	}
	return l
}

func helpLines() []string {
	rows := [][2]string{
		{"↑↓ j k, wheel", "move"},
		{"click", "select; click again = enter"},
		{"agents", "point at one in the Agents panel: click or enter jumps, ↑↓ moves, x x closes, wheel scrolls"},
		{"enter", "jump to the row's agent, or start one (a task asks which repo unless CUTIE_REPO_MAP has it)"},
		{"p", "send a prompt to the row's agent"},
		{"x x", "close the row's agent pane (asks first)"},
		{"w", "watch a PR: wake the agent on new feedback / a re-request"},
		{"a", "queue a review: agents review one PR at a time (again to unqueue)"},
		{"V V", "approve someone else's open non-draft PR after confirming its commit; esc cancels"},
		{"m", "review mode of the PR: copilot waits for your OK; autopilot, when reviews.autopilot is on, posts, approves / requests changes and opens follow-up issues (works mid-review)"},
		{"o", "open the PR, issue or task in the browser"},
		{"tab, 1–5", "Mine / Review, then Issues / ClickUp / Linear as CUTIE_TRACKERS turns them on"},
		{"/", "filter by text (esc clears)"},
		{"s", "sort: urgent → updated → waiting"},
		{"g", "group on/off"},
		{"u", "review tab: group by author / by repo"},
		{"space", "fold or unfold a group"},
		{"b / d", "hide or show bots / drafts"},
		{"r", "refresh now"},
		{"R", "force: refresh and run watchers now"},
		{"drag a border", "resize panels (saved)"},
		{"=", "reset panel sizes"},
		{"D / [ / ]", "details on narrow terminals / scroll details"},
		{"H / A", "history / actions"},
		{"< / >", "move a queued review earlier or later; < on the first keeps it first"},
		{"L", "choose a linked pull request on the selected issue"},
		{"? / esc", "close help"},
	}
	var l []string
	for _, r := range rows {
		l = append(l, accent.Render(utils.Fit(r[0], 15))+r[1])
	}
	return append(l, "", dim.Render("Watchers pause when the 5h Claude window passes CUTIE_GUARD (default 85%)."),
		dim.Render(`The guard needs omp and usage.limits = "omp".`))
}

// ---- agents & tokens ----

func (m model) agentsTitle() string {
	var used total
	for _, a := range m.agents {
		used.add(a)
	}
	t := fmt.Sprintf("Agents · %d · %s", len(m.agents), used)
	if n := len(m.queue); n > 0 {
		t += fmt.Sprintf(" · ⧗ %d queued", n)
	}
	if n := m.agentsBelow(); n > 0 {
		t += fmt.Sprintf(" · ↓ %d more", n)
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
	if m.queueMissing == m.queue[0] && hold == "" {
		hold = "waiting for clone approval"
	}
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
		left := fmt.Sprintf("%s %s%s %s", dim.Render(fmt.Sprint(i+1)), m.queueMark(p), bold.Render(ref(p)), prettyTitle(p.Title, plain))
		l = append(l, utils.Spread(left, m.modeMark(p)+" "+statusPill(p.Status), w))
	}
	if more := len(m.queue) - queueShown; more > 0 {
		l = append(l, dim.Render(fmt.Sprintf("… %d more", more)))
	}
	return append(l, "")
}

// queueMark marks a queued PR put first (↑) or opened by a reviews.priority person (★).
func (m model) queueMark(p github.PR) string {
	switch {
	case m.front[p.Key()]:
		return accent.Render("↑") + " "
	case m.isPriority(p):
		return warn.Render("★") + " "
	}
	return ""
}

// author is a review PR's author, starred when they are in reviews.priority.
func (m model) author(p github.PR) string {
	if m.isPriority(p) {
		return warn.Render("★ @" + p.Author)
	}
	return dim.Render("@" + p.Author)
}

// modeMark is a review PR's mode as a short coloured tag.
func (m model) modeMark(p github.PR) string {
	if m.modeFor(p) == agents.Autopilot {
		return fg(cLavender, "✈ autopilot")
	}
	return dim.Render("✋ copilot")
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

// amount is dollars when known (cost ≥ 0), else tokens.
func amount(cost float64, tokens int64) string {
	if cost >= 0 {
		return utils.Money(cost)
	}
	return utils.Tokens(tokens) + " tok"
}

// agentUsage is what an agent has used, in dollars or tokens; "" when unknown.
func agentUsage(a herdr.Agent) string {
	switch {
	case a.Cost >= 0:
		return utils.Money(a.Cost)
	case a.Tokens >= 0:
		return utils.Tokens(a.Tokens) + " tok"
	}
	return ""
}

// total adds up agents' usage, keeping dollars and tokens apart: agents of one kind
// report dollars (omp) and of another tokens (Claude Code), and they do not convert.
type total struct {
	cost   float64
	tokens int64
}

func (t *total) add(a herdr.Agent) {
	t.cost += max(a.Cost, 0)
	t.tokens += max(a.Tokens, 0)
}

func (t total) zero() bool { return t.cost == 0 && t.tokens == 0 }

// String is "$3.20", "1.2M tok" or both; "$0.00" when nothing is known.
func (t total) String() string {
	if t.tokens == 0 {
		return utils.Money(t.cost)
	}
	if t.cost == 0 {
		return utils.Tokens(t.tokens) + " tok"
	}
	return utils.Money(t.cost) + " · " + utils.Tokens(t.tokens) + " tok"
}

func (m model) tokensBody(w int) []string {
	l := append(m.gptLines(w), "", bold.Render("Claude"))
	switch {
	case m.cfg.Limits == config.LimitsNone:
	case !m.cfg.HasOmp:
		l = append(l, dim.Render("plan limits come from omp, which is not installed"))
	case len(m.limits) == 0:
		l = append(l, dim.Render("plan limits loading…"))
	}
	for _, lim := range m.limits {
		l = append(l, limitRow(lim, w))
	}
	cap := ""
	if m.cfg.MaxAgents > 0 {
		cap = fmt.Sprintf(" · at most %d agents", m.cfg.MaxAgents)
	}
	if m.paused {
		l = append(l, bad.Render(fmt.Sprintf("⏸ watchers paused (5h ≥ %.0f%%)", m.cfg.Guard*100)))
	} else {
		next := "next check soon"
		if !m.watchedAt.IsZero() {
			next = "next check in " + utils.Duration(time.Until(m.watchedAt.Add(m.cfg.WatchGap)))
		}
		guard := fmt.Sprintf("pause at 5h ≥ %.0f%%", m.cfg.Guard*100)
		if !m.readsLimits() {
			guard = "no spending guard (no 5h limit to watch)"
		}
		l = append(l, dim.Render(fmt.Sprintf("watchers: %s · %s%s", next, guard, cap)))
	}

	s := m.stats
	switch {
	case m.cfg.Spend == config.SpendNone:
		return l
	case m.cfg.Spend == config.SpendOmp && !m.cfg.HasOmp:
		return append(l, "", dim.Render("usage comes from omp, which is not installed"))
	case s == nil:
		return append(l, "", dim.Render("usage loading…"))
	}
	if s.Priced() {
		l = append(l, "", bold.Render(utils.Money(s.Cost))+dim.Render(" · "+utils.Tokens(s.Tokens)+" tokens"))
	} else {
		l = append(l, "", bold.Render(utils.Tokens(s.Tokens))+dim.Render(" tokens"))
	}
	l = append(l, sparkline(s.HourlyTokens, w))
	l = append(l, utils.Spread(dim.Render("-24h"), dim.Render("now"), min(w, len(s.HourlyTokens))))
	// Shares are compared in dollars when the source has prices, else in tokens.
	part := func(sh usage.Share) float64 { return float64(sh.Tokens) / float64(max(s.Tokens, 1)) }
	if s.Priced() {
		part = func(sh usage.Share) float64 { return sh.Cost / s.Cost }
	}
	if s.Cost > 0 || !s.Priced() && s.Tokens > 0 {
		var ms []string
		for _, sh := range s.Models {
			if pct := part(sh) * 100; pct >= 1 {
				ms = append(ms, fmt.Sprintf("%s %.0f%%", strings.SplitN(sh.Name, "-", 2)[0], pct))
			}
		}
		l = append(l, dim.Render(strings.Join(ms, " · ")))
	}
	for i, f := range s.Folders {
		if i == 3 {
			break
		}
		l = append(l, utils.Spread(dim.Render(f.Name), amount(f.Cost, f.Tokens), w))
	}
	return l
}
