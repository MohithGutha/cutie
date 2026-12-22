package ui

import (
	"fmt"
	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/usage"
	"github.com/rohansharmasitoula/cutie/internal/utils"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var (
	cAccent = lipgloss.Color("12")
	cDim    = lipgloss.Color("8")
	cGood   = lipgloss.Color("10")
	cWarn   = lipgloss.Color("11")
	cBad    = lipgloss.Color("9")
	cPurple = lipgloss.Color("13")
	cCyan   = lipgloss.Color("14")

	bold   = lipgloss.NewStyle().Bold(true)
	dim    = lipgloss.NewStyle().Foreground(cDim)
	accent = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	good   = lipgloss.NewStyle().Foreground(cGood)
	warn   = lipgloss.NewStyle().Foreground(cWarn)
	bad    = lipgloss.NewStyle().Foreground(cBad)
	sel    = lipgloss.NewStyle().Reverse(true)

	statusColor = map[github.Status]lipgloss.Color{
		github.StatusDraft:           cDim,
		github.StatusInReview:        cWarn,
		github.StatusNeedsWork:       cBad,
		github.StatusApproved:        cGood,
		github.StatusToReview:        cPurple,
		github.StatusReRequested:     cBad,
		github.StatusReviewedUpdated: cWarn,
		github.StatusReviewed:        cDim,
	}
	agentColor = map[string]lipgloss.Color{
		"working": cGood, "blocked": cBad, "idle": cWarn, "done": cCyan, "unknown": cDim,
	}
)

func fg(c lipgloss.Color, s string) string { return lipgloss.NewStyle().Foreground(c).Render(s) }

func usageColor(frac float64) lipgloss.Color {
	switch {
	case frac >= 0.85:
		return cBad
	case frac >= 0.6:
		return cWarn
	}
	return cGood
}

func bar(frac float64, w int) string {
	n := min(max(int(frac*float64(w)+0.5), 0), w)
	return fg(usageColor(frac), strings.Repeat("█", n)) + dim.Render(strings.Repeat("░", w-n))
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
	return fg(cCyan, b.String())
}

// panel draws a rounded box of exactly w×h cells with a title in the top border.
func panel(title string, body []string, w, h int, focused bool) string {
	if w < 4 || h < 2 {
		return ""
	}
	bc := cDim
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
	headerH = 1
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

func (m model) headerBar() string {
	parts := []string{accent.Render("✿ cutie")}
	if m.login != "" {
		parts = append(parts, dim.Render("@"+m.login))
	}
	if m.rate.Limit > 0 {
		used := 1 - float64(m.rate.Remaining)/float64(m.rate.Limit)
		parts = append(parts, "gh "+fg(usageColor(used), fmt.Sprintf("%d left", m.rate.Remaining))+dim.Render(" ↺"+utils.Until(m.rate.ResetAt)))
	}
	for _, l := range m.limits {
		parts = append(parts, fmt.Sprintf("%s %s %s %s", l.Window, bar(l.Used, 10), fg(usageColor(l.Used), fmt.Sprintf("%.0f%%", l.Used*100)), dim.Render("↺"+utils.Until(l.ResetsAt))))
	}
	if m.stats != nil {
		parts = append(parts, "24h "+bold.Render(amount(m.stats.Cost, m.stats.Tokens)))
	}
	counts := map[string]int{}
	for _, a := range m.agents {
		counts[a.Status]++
	}
	if n := counts["working"]; n > 0 {
		parts = append(parts, good.Render(fmt.Sprintf("● %d working", n)))
	}
	if n := counts["blocked"]; n > 0 {
		parts = append(parts, bad.Bold(true).Render(fmt.Sprintf("▲ %d need you", n)))
	}
	if n := len(m.modes); n > 0 && m.cfg.Autopilot {
		parts = append(parts, bad.Render(fmt.Sprintf("✈ %d on autopilot", n)))
	}
	if n := len(m.queue); n > 0 {
		parts = append(parts, warn.Render(fmt.Sprintf("⧗ %d queued", n)))
	}
	if m.latest != "" {
		parts = append(parts, good.Bold(true).Render("⬆ upstream "+m.latest+" · ? shows how"))
	}
	if m.paused {
		what := "watchers"
		if len(m.queue) > 0 {
			what = "watchers and queue"
		}
		parts = append(parts, bad.Render("⏸ "+what+" paused"))
	}
	right := dim.Render("⟳ refreshing")
	if !m.loading && !m.refreshed.IsZero() {
		right = dim.Render("⟳ " + utils.Ago(m.refreshed))
	}
	return utils.Spread(" "+strings.Join(parts, dim.Render("  │  ")), right+" ", m.width)
}

func (m model) footer() string {
	var line1 string
	switch m.mode {
	case inputFilter:
		line1 = accent.Render(" / ") + m.input.View() + dim.Render("   enter keep · esc clear")
	case inputPrompt:
		name := ""
		if w, ok := m.selectedWork(); ok {
			name = w.agent
		}
		line1 = accent.Render(" → "+name+" ") + m.input.View() + dim.Render("   enter send · esc cancel")
	default:
		if m.statusErr {
			line1 = bad.Render(" " + m.status)
		} else {
			line1 = dim.Render(" " + m.status)
		}
	}
	keys := " enter agent · a queue review · A queue first · m copilot/autopilot (per PR) · w watch · p prompt · x close agent · o open · tab mine/review/issues · / filter · s sort · g group · b bots · d drafts · space fold · R force · drag borders to resize · = reset · ? help · q quit"
	if !m.cfg.Autopilot {
		keys = strings.Replace(keys, " · m copilot/autopilot (per PR)", "", 1)
	}
	return utils.Fit(line1, m.width) + "\n" + dim.Render(utils.Fit(keys, m.width))
}

// ---- list ----

func (m model) listTitle() string {
	t := fmt.Sprintf("PRs · sort %s", m.sort)
	if m.tab == tabIssues {
		t = "Issues assigned to you · sort " + m.sort.String()
	}
	if m.grouped {
		t += " · by repo"
	}
	if m.filter != "" {
		t += " · filter “" + m.filter + "”"
	}
	return t
}

func (m model) listBody(w int) []string {
	tab := func(label string, n int, on bool) string {
		s := fmt.Sprintf(" %s %d ", label, n)
		if on {
			return lipgloss.NewStyle().Reverse(true).Bold(true).Foreground(cAccent).Render(s)
		}
		return dim.Render(s)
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
	tabs := tab("Mine", len(m.mine), m.tab == tabMine) + " " + tab("Review", len(m.review), m.tab == tabReview) + " " + tab("Issues", len(m.issues), m.tab == tabIssues)
	var notes []string
	if n := countNeed(m.mine); n > 0 {
		notes = append(notes, bad.Render(fmt.Sprintf("%d need you", n)))
	}
	if n := countNeed(m.review); n > 0 {
		notes = append(notes, fg(cPurple, fmt.Sprintf("%d to review", n)))
	}
	if h := m.hiddenCount(); h > 0 {
		notes = append(notes, dim.Render(fmt.Sprintf("%d hidden", h)))
	}
	lines := []string{utils.Spread(tabs, strings.Join(notes, dim.Render(" · ")), w)}

	its := m.items()
	if len(its) == 0 {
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

func (m model) renderItem(it item, selected bool, w int) string {
	if it.header {
		arrow := "▾"
		if m.collapsed[m.collapseKey(it.repo)] {
			arrow = "▸"
		}
		line := accent.Render(arrow+" "+it.label) + dim.Render(fmt.Sprintf("  %d", it.count))
		if selected {
			return sel.Render(utils.Fit(ansi.Strip(line), w))
		}
		return line
	}
	if it.issue != nil {
		return m.renderIssue(*it.issue, it.label, selected, w)
	}
	p := *it.pr
	watch := " "
	if _, ok := m.watches[p.Key()]; ok {
		watch = fg(cCyan, "◉")
	}
	ci := map[string]string{"SUCCESS": good.Render("✓"), "FAILURE": bad.Render("✗"), "ERROR": bad.Render("✗"), "PENDING": warn.Render("•"), "EXPECTED": warn.Render("•")}[p.CI]
	if ci == "" {
		ci = " "
	}
	badge := utils.Fit(fg(statusColor[p.Status], p.Status.Label()), 11)
	ref := fmt.Sprintf("#%d", p.Number)
	if !m.grouped {
		ref = it.label + " " + ref
	}
	indent := ""
	if it.depth > 0 {
		indent = strings.Repeat("  ", it.depth-1) + dim.Render("└ ")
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
		right = append(right, m.author(p))
	}
	if wait := utils.Ago(p.LastCommit); wait != "" {
		right = append(right, fg(waitColor(time.Since(p.LastCommit)), wait))
	}

	left := fmt.Sprintf(" %s %s %s %s%s %s", watch, badge, ci, indent, bold.Render(ref), p.Title)
	line := utils.Spread(left, strings.Join(right, "  "), w)
	if selected {
		return sel.Render(ansi.Strip(line))
	}
	return line
}

// agentCell is a row's agent status (with cost) or "starting", if any.
func (m model) agentCell(wk work) []string {
	if a, ok := m.byName[wk.agent]; ok {
		cell := "● " + a.Status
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

func (m model) renderIssue(i github.Issue, label string, selected bool, w int) string {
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
		right = append(right, fg(cPurple, strings.Join(i.Labels, ",")))
	}
	if i.Comments > 0 {
		right = append(right, dim.Render(fmt.Sprintf("💬%d", i.Comments)))
	}
	right = append(right, dim.Render("@"+i.Author), fg(waitColor(time.Since(i.UpdatedAt)), utils.Ago(i.UpdatedAt)))

	left := fmt.Sprintf("   %s %s %s", utils.Fit(fg(cCyan, "issue"), 11), bold.Render(ref), i.Title)
	line := utils.Spread(left, strings.Join(right, "  "), w)
	if selected {
		return sel.Render(ansi.Strip(line))
	}
	return line
}

// linkedRef is "#N", with the repo when the PR lives in another repo than the issue.
func linkedRef(i github.Issue, lp github.LinkedPR) string {
	if lp.Repo != i.Repo {
		return fmt.Sprintf("%s#%d", lp.Repo[strings.LastIndex(lp.Repo, "/")+1:], lp.Number)
	}
	return fmt.Sprintf("#%d", lp.Number)
}

// linkedColor: merged green, draft dim, open cyan.
func linkedColor(lp github.LinkedPR) lipgloss.Color {
	switch {
	case lp.State == "MERGED":
		return cGood
	case lp.IsDraft:
		return cDim
	}
	return cCyan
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
	l := []string{bold.Render(fmt.Sprintf("Linked PRs (%d)", len(i.Linked)))}
	for _, lp := range i.Linked {
		state := strings.ToLower(lp.State)
		if lp.IsDraft && lp.State == "OPEN" {
			state = "draft"
		}
		line := fg(linkedColor(lp), linkedRef(i, lp)) + " " + dim.Render(state)
		if p, ok := known[fmt.Sprintf("%s#%d", lp.Repo, lp.Number)]; ok {
			line = fg(linkedColor(lp), linkedRef(i, lp)) + " " + p.Title + dim.Render(" · ") + fg(statusColor[p.Status], p.Status.Label())
		}
		l = append(l, line)
	}
	return append(l, "")
}

// waitColor warms with time since the last push: fresh, a day, several days.
func waitColor(d time.Duration) lipgloss.Color {
	switch {
	case d >= 3*24*time.Hour:
		return cBad
	case d >= 24*time.Hour:
		return cWarn
	}
	return cDim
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
		return "Detail", []string{dim.Render("select a PR or issue")}
	}
	if it.header {
		if m.tab == tabIssues {
			return it.repo, []string{fmt.Sprintf("%d issue(s) assigned to you", it.count), "", dim.Render("space folds the group")}
		}
		return it.repo, m.repoSummary(it.repo)
	}
	if it.issue != nil {
		return m.issueDetail(*it.issue, w)
	}
	p := *it.pr
	var l []string
	add := func(s ...string) { l = append(l, s...) }

	add(bold.Render(p.Title))
	star := ""
	if m.isPriority(p) {
		star = "★ "
	}
	meta := fmt.Sprintf("%s → %s · %s@%s · updated %s ago", p.Branch, p.Base, star, p.Author, utils.Ago(p.UpdatedAt))
	add(dim.Render(meta))
	state := fg(statusColor[p.Status], p.Status.Label())
	if p.Decision != "" {
		state += dim.Render(" · " + strings.ToLower(strings.ReplaceAll(p.Decision, "_", " ")))
	}
	if !p.LastCommit.IsZero() {
		state += dim.Render(" · last push " + utils.Ago(p.LastCommit) + " ago")
	}
	if _, ok := m.watches[p.Key()]; ok {
		state += fg(cCyan, " · ◉ watching")
	}
	if pos := m.queuePos(p.Key()); pos > 0 {
		state += warn.Render(fmt.Sprintf(" · ⧗ %d of %d in the review queue", pos, len(m.queue)))
	}
	add(state, "")

	// Checks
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
		cl := bold.Render("Checks ") + good.Render(fmt.Sprintf("✓ %d", pass))
		if fail > 0 {
			cl += "  " + bad.Render(fmt.Sprintf("✗ %d", fail))
		}
		if pend > 0 {
			cl += "  " + warn.Render(fmt.Sprintf("• %d", pend))
		}
		if len(failed) > 0 {
			cl += dim.Render("  " + strings.Join(failed, ", "))
		}
		add(cl)
	}

	// Reviewers
	if len(p.Reviewers) > 0 {
		var rs []string
		for _, r := range p.Reviewers {
			mark := map[string]string{"APPROVED": good.Render("✓"), "CHANGES_REQUESTED": bad.Render("✗"), "COMMENTED": dim.Render("💬"), "REQUESTED": warn.Render("⏳"), "DISMISSED": dim.Render("–")}[r.State]
			rs = append(rs, r.Login+" "+mark)
		}
		add(bold.Render("Reviewers ") + strings.Join(rs, dim.Render(" · ")))
	}

	what := ""
	if p.Status.Actionable() {
		what = "a reviewer"
		if p.Mine {
			what = "an orchestrator"
		}
	}
	if !p.Mine {
		how := " · m switches, also mid-review"
		if !m.cfg.Autopilot {
			how = " · autopilot is off (reviews.autopilot)"
		}
		add(bold.Render("Review mode ") + m.modeMark(p) + dim.Render(how))
		if m.modeFor(p) == agents.Autopilot {
			add(dim.Render("posts the review with a verdict and opens follow-up issues by itself"))
		} else {
			add(dim.Render("drafts the review, verdict and follow-up issues, then waits for your OK"))
		}
	}
	add("")
	add(m.agentLines(prWork(p), what)...)

	// Threads go last: they can be long, and the panel cuts what does not fit.
	if n := p.Unresolved(); n > 0 {
		head := fmt.Sprintf("Unresolved threads (%d)", n)
		if r := n - p.Open(); r > 0 {
			head += fmt.Sprintf(" · %d waiting on the reviewer (replied or re-requested)", r)
		}
		add("", bold.Render(head))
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
	return fmt.Sprintf("%s #%d", p.Repo, p.Number), l
}

// agentLines is the detail pane's agent section: the live agent with its latest output,
// "starting", or how to start one (as `what`, empty when there is nothing to do).
func (m model) agentLines(wk work, what string) []string {
	if a, ok := m.byName[wk.agent]; ok {
		head := bold.Render("Agent ") + wk.agent + " " + fg(agentColor[a.Status], "● "+a.Status)
		if c := agentUsage(a); c != "" {
			head += dim.Render(" · ") + c
		}
		l := []string{head}
		if m.tailFor == wk.agent {
			for _, t := range m.tail {
				l = append(l, dim.Render("  › "+t))
			}
		}
		return l
	}
	if m.inflight[wk.key] {
		return []string{dim.Render("Agent " + wk.agent + " starting…")}
	}
	if what != "" {
		return []string{accent.Render("⏎ enter") + dim.Render(" starts "+what+" as "+wk.agent)}
	}
	return nil
}

func (m model) issueDetail(i github.Issue, w int) (string, []string) {
	l := []string{
		bold.Render(i.Title),
		dim.Render(fmt.Sprintf("@%s · opened %s ago · updated %s ago", i.Author, utils.Ago(i.CreatedAt), utils.Ago(i.UpdatedAt))),
	}
	var meta []string
	if len(i.Labels) > 0 {
		meta = append(meta, fg(cPurple, strings.Join(i.Labels, " · ")))
	}
	meta = append(meta, dim.Render(fmt.Sprintf("%d comment(s)", i.Comments)))
	l = append(l, strings.Join(meta, dim.Render(" · ")), "")
	l = append(l, m.linkedLines(i)...)
	l = append(l, m.agentLines(issueWork(i), "an agent on the issue")...)

	// The body goes last: it can be long, and the panel cuts what does not fit.
	if body := strings.TrimSpace(strings.ReplaceAll(i.Body, "\r", "")); body != "" {
		l = append(l, "", bold.Render("Description"))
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
		if p.Repo != repo {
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
			l = append(l, fmt.Sprintf("%s %d", utils.Fit(fg(statusColor[s], s.Label()), 12), counts[s]))
		}
	}
	if !used.zero() {
		l = append(l, "", "agents on this repo's PRs: "+used.String())
	}
	return append(l, "", dim.Render("space folds the group"))
}

func helpLines() []string {
	rows := [][2]string{
		{"↑↓ j k, wheel", "move"},
		{"click", "select; click again = enter"},
		{"enter", "jump to the row's agent, or start one"},
		{"p", "send a prompt to the row's agent"},
		{"x x", "close the row's agent pane (asks first)"},
		{"w", "watch a PR: wake the agent on new feedback / a re-request"},
		{"a", "queue a review: agents review one PR at a time (again to unqueue)"},
		{"A", "queue a review first, ahead of ★ reviews.priority PRs"},
		{"m", "review mode of the PR: copilot waits for your OK; autopilot, when reviews.autopilot is on, posts, approves / requests changes and opens follow-up issues (works mid-review)"},
		{"o", "open the PR or issue in the browser"},
		{"tab, 1, 2, 3", "Mine / Review / Issues"},
		{"/", "filter by text (esc clears)"},
		{"s", "sort: urgent → updated → waiting"},
		{"g", "group by repo on/off"},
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
	return append(l, "", dim.Render("Watchers pause when the 5h Claude window passes CUTIE_GUARD (default 85%)."),
		dim.Render(`The guard needs omp and usage.limits = "omp".`))
}

// ---- agents & tokens ----

func (m model) agentsTitle() string {
	t := fmt.Sprintf("Agents · %d", len(m.agents))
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
		left := fmt.Sprintf("%s %s%s %s", dim.Render(fmt.Sprint(i+1)), m.queueMark(p), bold.Render(ref(p)), p.Title)
		l = append(l, utils.Spread(left, m.modeMark(p)+" "+fg(statusColor[p.Status], p.Status.Label()), w))
	}
	if more := len(m.queue) - queueShown; more > 0 {
		l = append(l, dim.Render(fmt.Sprintf("… %d more", more)))
	}
	return append(l, "")
}

// queueMark marks a queued PR put first with A (↑) or opened by a reviews.priority person (★).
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
		return bad.Render("✈ auto")
	}
	return dim.Render("✋ co")
}

func (m model) agentsBody(w int) []string {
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
	l := m.queueLines(w)
	if len(as) == 0 {
		return append(l, dim.Render("no agents running"))
	}
	var used total
	var rows []string
	for _, a := range as {
		used.add(a)
		label := a.Label()
		if a.Name == "" {
			label = dim.Render(label)
		}
		rows = append(rows, utils.Spread(fg(agentColor[a.Status], "●")+" "+label, dim.Render(agentUsage(a)), w))
	}
	l = append(l, utils.Spread(dim.Render("blocked first"), dim.Render("total "+used.String()), w))
	return append(l, rows...)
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
	var l []string
	switch {
	case m.cfg.Limits == config.LimitsNone:
	case !m.cfg.HasOmp:
		l = append(l, dim.Render("plan limits come from omp, which is not installed"))
	case len(m.limits) == 0:
		l = append(l, dim.Render("plan limits loading…"))
	}
	bw := max(w-20, 6)
	for _, lim := range m.limits {
		l = append(l, fmt.Sprintf("%-3s%s %s %s", lim.Window, bar(lim.Used, bw), fg(usageColor(lim.Used), fmt.Sprintf("%3.0f%%", lim.Used*100)), dim.Render("↺"+utils.Until(lim.ResetsAt))))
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
