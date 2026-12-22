package ui

// ClickUp and Linear tasks: their tabs, rows and detail, and starting an agent on one in
// the repo CUTIE_REPO_MAP gives it, or one you pick.

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/clones"
	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
	"github.com/rohansharmasitoula/cutie/internal/utils"

	tea "github.com/charmbracelet/bubbletea"
)

type tasksMsg struct {
	src   tracker.Source
	tasks []tracker.Task
	err   error
}
type taskTickMsg struct{}

// tabs are the tabs shown, in order: Mine and Review, then the task lists that are on.
func (m model) tabs() []int {
	t := []int{tabMine, tabReview}
	if m.cfg.Issues {
		t = append(t, tabIssues)
	}
	if m.cfg.ClickUp {
		t = append(t, tabClickUp)
	}
	if m.cfg.Linear {
		t = append(t, tabLinear)
	}
	return t
}

// nextTab is the tab after the current one, or before it, wrapping around.
func (m model) nextTab(forward bool) int {
	tabs := m.tabs()
	i := slices.Index(tabs, m.tab)
	if forward {
		return tabs[(i+1)%len(tabs)]
	}
	return tabs[(i+len(tabs)-1)%len(tabs)]
}

// tabSource is the tracker a tab lists, if it is a task tab.
func tabSource(tab int) (tracker.Source, bool) {
	switch tab {
	case tabClickUp:
		return tracker.ClickUp, true
	case tabLinear:
		return tracker.Linear, true
	}
	return "", false
}

// sources are the trackers that are on.
func (m model) sources() []tracker.Source {
	var s []tracker.Source
	if m.cfg.ClickUp {
		s = append(s, tracker.ClickUp)
	}
	if m.cfg.Linear {
		s = append(s, tracker.Linear)
	}
	return s
}

// fetchTasks polls each tracker that is on and not still answering the last poll.
// taskBusy is a map, so marking it here marks the model the caller keeps.
func (m model) fetchTasks() tea.Cmd {
	var cmds []tea.Cmd
	for _, src := range m.sources() {
		if m.taskBusy[src] {
			continue
		}
		m.taskBusy[src] = true
		be := m.be
		cmds = append(cmds, func() tea.Msg {
			ts, err := be.Tasks(src)
			return tasksMsg{src, ts, err}
		})
	}
	return tea.Batch(cmds...)
}

// gotTasks keeps a tracker's tasks. An error shows once, not on every poll, and the
// tasks from the last good poll stay listed.
func (m model) gotTasks(msg tasksMsg) model {
	delete(m.taskBusy, msg.src)
	if msg.err != nil {
		if e := msg.err.Error(); m.taskErr[msg.src] != e {
			m.taskErr[msg.src] = e
			m.setStatus(e, true)
		}
		return m
	}
	delete(m.taskErr, msg.src)
	if m.taskUpdated == nil {
		m.taskUpdated = map[tracker.Source]time.Time{}
	}
	m.taskUpdated[msg.src] = time.Now()
	delete(m.savedTasks, msg.src)
	m.tasks[msg.src] = msg.tasks
	return m
}

// visibleTasks is a task tab after the filter. Urgent sorts by priority (none last),
// then newest activity; updated is newest first, waiting oldest first.
func (m model) visibleTasks(src tracker.Source) []tracker.Task {
	f := strings.ToLower(m.filter)
	var out []tracker.Task
	for _, t := range m.tasks[src] {
		text := strings.Join(append([]string{t.Ref, t.Title, t.Status, t.Group, t.Creator}, t.Labels...), " ")
		if f == "" || strings.Contains(strings.ToLower(text), f) {
			out = append(out, t)
		}
	}
	rank := func(t tracker.Task) int {
		if t.Priority == 0 {
			return 5
		}
		return t.Priority
	}
	sort.SliceStable(out, func(a, b int) bool {
		x, y := out[a], out[b]
		switch m.sort {
		case sortWaiting:
			return x.UpdatedAt.Before(y.UpdatedAt)
		case sortUrgent:
			if rank(x) != rank(y) {
				return rank(x) < rank(y)
			}
		}
		return x.UpdatedAt.After(y.UpdatedAt)
	})
	return out
}

// taskItems lists a tracker's tasks, under a header per ClickUp list or Linear team
// when grouped. Subtasks nest under their parent in the tracker's own order and follow
// it into its group; the sort orders the top level. A subtask whose parent is not
// listed (not assigned to you, or hidden by the filter) stands at the top level.
func (m model) taskItems(src tracker.Source) []item {
	ts := m.visibleTasks(src)
	listed := map[string]bool{}
	for _, t := range ts {
		listed[t.ID] = true
	}
	kids := map[string][]int{}
	var roots []int
	for k, t := range ts {
		if t.Parent != "" && t.Parent != t.ID && listed[t.Parent] {
			kids[t.Parent] = append(kids[t.Parent], k)
		} else {
			roots = append(roots, k)
		}
	}
	for _, ks := range kids {
		sort.SliceStable(ks, func(a, b int) bool { return ts[ks[a]].Order < ts[ks[b]].Order })
	}

	type row struct {
		k, depth int
		group    string
	}
	var rows []row
	seen := make([]bool, len(ts))
	var walk func(k, depth int, group string)
	walk = func(k, depth int, group string) {
		if seen[k] {
			return
		}
		seen[k] = true
		rows = append(rows, row{k, depth, group})
		for _, c := range kids[ts[k].ID] {
			walk(c, depth+1, group)
		}
	}
	for _, k := range roots {
		walk(k, 0, ts[k].Group)
	}
	for k := range ts { // a parent loop, which a tracker should never send, still lists
		walk(k, 0, ts[k].Group)
	}
	return m.groupRows(len(rows), false, func(i int) string { return rows[i].group }, func(i int) item {
		r := rows[i]
		return item{task: &ts[r.k], depth: r.depth, subs: len(kids[ts[r.k].ID])}
	})
}

// subtasks are t's subtasks among all the tracker's tasks (the filter aside), in the
// tracker's order.
func (m model) subtasks(t tracker.Task) []tracker.Task {
	var out []tracker.Task
	for _, x := range m.tasks[t.Source] {
		if x.Parent == t.ID && x.ID != t.ID {
			out = append(out, x)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Order < out[b].Order })
	return out
}

func taskWork(t tracker.Task) work {
	return work{key: t.Key(), url: t.URL, agent: agents.TaskName(t), tab: agents.TaskTabLabel(t), label: t.Ref}
}

// taskRepo is the repo CUTIE_REPO_MAP gives the task's most specific place, and that
// place; both "" when none is mapped.
func (m model) taskRepo(t tracker.Task) (repo, place string) {
	for _, p := range t.Places {
		if r, ok := m.cfg.RepoMap[strings.ToLower(p)]; ok && p != "" {
			return r, p
		}
	}
	return "", ""
}

// pickKey remembers the repo picked for a ClickUp list or Linear team, to offer it first
// next time.
func pickKey(t tracker.Task) string { return string(t.Source) + "/" + t.Group }

// picker chooses the repo for a task no CUTIE_REPO_MAP entry covers.
type picker struct {
	task  tracker.Task
	repos []string
	sel   int // index into matches
}

// matches are the repos whose name contains q.
func (p picker) matches(q string) []string {
	q = strings.ToLower(strings.TrimSpace(q))
	var out []string
	for _, r := range p.repos {
		if strings.Contains(strings.ToLower(r), q) {
			out = append(out, r)
		}
	}
	return out
}

// repoChoices are the clones in the configured folders, each by the name that opens it
// (see clones.List): a clone no name reaches is left out. Demo mode offers its made-up
// repos.
func (m model) repoChoices() []string {
	seen := map[string]bool{}
	if m.cfg.Demo {
		for _, p := range m.allPRs() {
			seen[p.RepoName] = true
		}
		for _, i := range m.issues {
			seen[i.RepoName] = true
		}
	} else {
		for _, c := range clones.List(m.cfg.Folders) {
			if c.Repo != "" {
				seen[c.Repo] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// startTask starts an agent on the task in its mapped repo, or asks which repo.
func (m model) startTask(t tracker.Task) (model, tea.Cmd) {
	if repo, _ := m.taskRepo(t); repo != "" {
		return m.startTaskIn(t, repo)
	}
	repos := m.repoChoices()
	if len(repos) == 0 {
		m.setStatus(fmt.Sprintf("no clones in the configured folders to start %s in: add a folder in config.toml, or map it with CUTIE_REPO_MAP", t.Ref), true)
		return m, nil
	}
	m.pick = &picker{task: t, repos: repos, sel: max(slices.Index(repos, m.lastRepo[pickKey(t)]), 0)}
	m.mode = inputRepo
	m.input.SetValue("")
	return m, m.input.Focus()
}

// startTaskIn saves the task for its agent to read and starts the agent in repo.
func (m model) startTaskIn(t tracker.Task, repo string) (model, tea.Cmd) {
	repo = m.ownerRepo(repo)
	w := taskWork(t)
	w.repo, w.repoName = repo, repo
	file, err := m.writeTaskFile(t)
	prompt := ""
	if err == nil {
		prompt, err = m.prompts.TaskStart(t, file, m.workDir(repo))
	}
	m.inflight[w.key] = true
	m.setStatus("starting "+w.agent+" in "+repo+"…", false)
	return m, m.startWorkCmd(w, prompt, err, "started "+w.agent+" in "+repo)
}

// ownerRepo is the name a task's agent starts under. A folder name, as CUTIE_REPO_MAP
// or the picker may give, becomes the owner/name of a remote that leads back to that
// same clone (see clones.List), so the agent works in the clone named and, when its PRs
// open there too, in their herdr workspace. Anything else stays as given.
func (m model) ownerRepo(repo string) string {
	if strings.Contains(repo, "/") {
		return repo
	}
	dir, _, err := m.cloneFor(repo)
	if err != nil {
		return repo
	}
	for _, c := range clones.List(m.cfg.Folders) {
		if c.Dir == dir { // a name opened it, so List names it too
			repo = c.Repo
		}
	}
	return repo
}

// writeTaskFile saves the task where its agent reads it: cutie's tasks folder, or a
// temporary one in demo mode, which never writes to cutie's folder.
func (m model) writeTaskFile(t tracker.Task) (string, error) {
	dir := filepath.Join(state.Dir(), "tasks")
	if m.cfg.Demo {
		dir = filepath.Join(os.TempDir(), "cutie-demo-tasks")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	f := filepath.Join(dir, agents.TaskName(t)+".md")
	return f, os.WriteFile(f, []byte(t.Markdown()), 0o600)
}

// updatePicker handles keys while the repo picker is open: type to narrow, ↑↓ or tab to
// choose, enter to start, esc to cancel.
func (m model) updatePicker(msg tea.KeyMsg) (model, tea.Cmd) {
	p := m.pick
	ms := p.matches(m.input.Value())
	switch msg.String() {
	case "esc":
		m.mode, m.pick = inputNone, nil
		m.input.Blur()
		m.setStatus(p.task.Ref+": not started", false)
		return m, nil
	case "enter":
		if len(ms) == 0 {
			m.setStatus("no repo matches “"+m.input.Value()+"”", true)
			return m, nil
		}
		repo := ms[min(p.sel, len(ms)-1)]
		m.mode, m.pick = inputNone, nil
		m.input.Blur()
		m.lastRepo[pickKey(p.task)] = repo
		return m.startTaskIn(p.task, repo)
	case "up", "shift+tab":
		p.sel = max(p.sel-1, 0)
		return m, nil
	case "down", "tab":
		p.sel = max(min(p.sel+1, len(ms)-1), 0)
		return m, nil
	}
	before := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.input.Value() != before {
		p.sel = 0
	}
	return m, cmd
}

// ---- view ----

// pickerFooter is the footer while the picker is open: the typed text, then the keys and
// the matching repos with the chosen one underlined, scrolled so it stays in sight. A
// repo shows by its short name unless two share it, as repo groups do.
func (m model) pickerFooter() (string, string) {
	p := m.pick
	labels := repoLabels(p.repos)
	line1 := accent.Render(" repo for "+p.task.Ref+" › ") + m.input.View()
	keys := strings.Join([]string{key("enter", "start"), key("↑↓", "choose"), key("esc", "cancel")}, "   ")
	ms := p.matches(m.input.Value())
	if len(ms) == 0 {
		return line1, keys + "   " + bad.Render("no repo matches")
	}
	sel := min(p.sel, len(ms)-1)
	var opts []string
	for i := max(sel-3, 0); i < len(ms); i++ {
		if i == sel {
			opts = append(opts, accent.Underline(true).Render(labels[ms[i]]))
		} else {
			opts = append(opts, dim.Render(labels[ms[i]]))
		}
	}
	return line1, keys + "   " + strings.Join(opts, "  ")
}

// taskPill is the tracker's status on a sky pill once work started, grey before.
func taskPill(t tracker.Task) string {
	tn := toneDim
	if t.Started {
		tn = toneSky
	}
	return pill(tn, ansi.Truncate(strings.ToLower(t.Status), pillW-2, "…"))
}

// priorityMark flags urgent (red), high (amber) and low (grey) priorities; normal and
// none show nothing.
func priorityMark(t tracker.Task) string {
	switch t.Priority {
	case 1:
		return bad.Render("‼ urgent")
	case 2:
		return warn.Render("↑ high")
	case 4:
		return dim.Render("↓ low")
	}
	return ""
}

// dueMark is the due date by day: red once past, amber today and tomorrow, else grey.
func dueMark(t tracker.Task, now time.Time) string {
	if t.Due.IsZero() {
		return ""
	}
	day := func(x time.Time) time.Time {
		y, mo, d := x.Local().Date()
		return time.Date(y, mo, d, 0, 0, 0, 0, time.Local)
	}
	switch days := int(day(t.Due).Sub(day(now)).Hours() / 24); {
	case days < 0:
		return bad.Render("overdue")
	case days == 0:
		return warn.Render("due today")
	case days == 1:
		return warn.Render("due tomorrow")
	}
	return dim.Render("due " + t.Due.Local().Format("Jan 2"))
}

// renderTask draws a task row: subtasks indented under their parent with └, a parent's
// subtask count on the right, and ↳ on a subtask whose parent is not listed.
func (m model) renderTask(it item, w int) string {
	t := *it.task
	ref := t.Ref
	if !m.grouped && t.Source == tracker.ClickUp && t.Group != "" && it.depth == 0 {
		ref = t.Group + " " + ref // a Linear ref already starts with its team
	}
	indent := ""
	switch {
	case it.depth > 0:
		indent = strings.Repeat("  ", it.depth-1) + dim.Render("└ ")
	case t.Parent != "":
		indent = dim.Render("↳ ")
	}
	right := m.agentCell(taskWork(t))
	for _, s := range []string{priorityMark(t), dueMark(t, time.Now())} {
		if s != "" {
			right = append(right, s)
		}
	}
	if len(t.Labels) > 0 {
		right = append(right, fg(cLavender, strings.Join(t.Labels, ",")))
	}
	if it.subs > 0 {
		right = append(right, dim.Render(fmt.Sprintf("%d sub", it.subs)))
	}
	right = append(right, waitStyle(time.Since(t.UpdatedAt)).Render(utils.Ago(t.UpdatedAt)))

	left := fmt.Sprintf("  %s %s%s %s", utils.Fit(taskPill(t), pillW), indent, bold.Render(ref), prettyTitle(t.Title, plain))
	return utils.Spread(left, strings.Join(right, "  "), w)
}

// repoLine says where the task's agent works: the mapped repo, or that cutie asks.
func (m model) repoLine(t tracker.Task) string {
	if repo, place := m.taskRepo(t); repo != "" {
		return kv("repo", repo+dim.Render(" · CUTIE_REPO_MAP "+place))
	}
	if last := m.lastRepo[pickKey(t)]; last != "" {
		return kv("repo", dim.Render("asks when you start; last time "+last))
	}
	return kv("repo", dim.Render("asks when you start (or set CUTIE_REPO_MAP)"))
}

func (m model) taskDetail(t tracker.Task, w int) (string, []string) {
	meta := []string{t.Source.Name()}
	if t.Group != "" {
		meta = append(meta, t.Group)
	}
	if t.Creator != "" {
		meta = append(meta, "by "+t.Creator)
	}
	if ago := utils.Ago(t.UpdatedAt); ago != "" {
		meta = append(meta, "updated "+ago+" ago")
	}
	l := []string{prettyTitle(t.Title, bold), dim.Render(strings.Join(meta, " · ")), rule(w), kv("status", taskPill(t))}
	if p := priorityMark(t); p != "" {
		l = append(l, kv("priority", p))
	}
	if d := dueMark(t, time.Now()); d != "" {
		l = append(l, kv("due", d+dim.Render(" · "+t.Due.Local().Format("Mon Jan 2"))))
	}
	if len(t.Labels) > 0 {
		l = append(l, kv("labels", fg(cLavender, strings.Join(t.Labels, " · "))))
	}
	if t.Parent != "" {
		parent := dim.Render("not assigned to you")
		for _, p := range m.tasks[t.Source] {
			if p.ID == t.Parent {
				parent = bold.Render(p.Ref) + " " + prettyTitle(p.Title, plain)
			}
		}
		l = append(l, kv("parent", parent))
	}
	for i, s := range m.subtasks(t) {
		label := ""
		if i == 0 {
			label = "subtasks"
		}
		l = append(l, kv(label, utils.Fit(taskPill(s), pillW)+" "+bold.Render(s.Ref)+" "+prettyTitle(s.Title, plain)))
	}
	l = append(l, m.repoLine(t))
	l = append(l, m.agentLines(taskWork(t), "an agent on the task")...)

	// The description goes last: it can be long, and the panel cuts what does not fit.
	if desc := strings.TrimSpace(strings.ReplaceAll(t.Description, "\r", "")); desc != "" {
		l = append(l, "", rule(w), bold.Render("Description"))
		for _, line := range strings.Split(ansi.Wrap(desc, max(w-2, 10), ""), "\n") {
			l = append(l, dim.Render(line))
		}
	}
	return t.Source.Name() + " " + t.Ref, l
}

// taskGroupDetail is the detail of a ClickUp list's or Linear team's header.
func (m model) taskGroupDetail(it item) []string {
	l := []string{kv("assigned", fmt.Sprintf("%d task(s)", it.count))}
	if repo, ok := m.cfg.RepoMap[strings.ToLower(it.repo)]; ok {
		return append(l, kv("repo", repo+dim.Render(" · CUTIE_REPO_MAP")))
	}
	return l
}

// tasksEmpty is what an empty task tab says: the tracker's error, or that it is still
// loading, or "nothing here" like the other tabs.
func (m model) tasksEmpty(src tracker.Source) string {
	if e := m.taskErr[src]; e != "" {
		return bad.Render("  " + e)
	}
	if _, ok := m.tasks[src]; !ok {
		return dim.Render("  loading from " + src.Name() + "…")
	}
	return dim.Render("  nothing here")
}
