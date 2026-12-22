// Package ui is the Bubble Tea dashboard.
package ui

import (
	"context"
	"errors"
	"fmt"
	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/clone"
	"github.com/rohansharmasitoula/cutie/internal/clones"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/omp"
	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/system"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
	"github.com/rohansharmasitoula/cutie/internal/usage"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	agentPollInterval = 3 * time.Second
	limitPollInterval = 60 * time.Second
	statsPollInterval = 5 * time.Minute
	// systemPollInterval is also the window CPU use is averaged over.
	systemPollInterval = 3 * time.Second
	// releasePollInterval is how often cutie looks for a newer release of itself.
	releasePollInterval = 12 * time.Hour
	tailLines           = 12
	// queueSettle is how long the review queue waits after any agent start or prompt,
	// so the agent list shows the new agent working before the next review is picked.
	queueSettle = 15 * time.Second
	// startGrace is how long a started agent counts toward agents.max_running while the
	// agent list does not show it yet.
	startGrace = 30 * time.Second
)

// ---- messages ----

type prsMsg struct {
	snap github.Snapshot
	err  error
}
type rateMsg struct{ rate github.RateLimit }
type agentsMsg struct {
	agents []herdr.Agent
	err    error
}
type tailMsg struct {
	name  string
	lines []string
}
type limitsMsg struct {
	limits []omp.Limit
	err    error
}
type gptMsg struct {
	accounts []omp.Account
	err      error
}
type statsMsg struct {
	stats usage.Stats
	err   error
}
type systemMsg struct {
	stats system.Stats
	err   error
}
type ghTickMsg struct{}
type agentTickMsg struct{}
type limitTickMsg struct{}
type statsTickMsg struct{}
type systemTickMsg struct{}
type releaseTickMsg struct{}
type flowerTickMsg struct{}

// releaseMsg carries the latest release tag; "" when it couldn't be read (offline, or
// no release yet), which is not worth an error line.
type releaseMsg struct{ tag string }
type dispatchMsg struct {
	key, note string
	err       error
	started   string // the agent a start opened; "" for a prompt or a close
	copilot   bool   // a copilot notice: the PR's saved autopilot goes once it lands
}
type readinessMsg struct {
	token string
	data  github.Readiness
	err   error
}
type approvalMsg struct {
	key    string
	sha    string
	result github.ApprovalResult
	err    error
}

// ---- model ----

type sortMode int

const (
	sortUrgent sortMode = iota
	sortUpdated
	sortWaiting
)

func (s sortMode) String() string {
	return [...]string{"urgent", "updated", "waiting"}[s]
}

type inputMode int

const (
	inputNone inputMode = iota
	inputFilter
	inputPrompt
	inputRepo // choosing the repo for a task's agent
)

type model struct {
	cfg     config.Config
	prompts agents.Prompts
	be      backend
	rate    github.RateLimit // GitHub GraphQL budget, from the last answer

	login  string
	mine   []github.PR
	review []github.PR
	issues []github.Issue
	// tasks are each tracker's tasks from its last good poll; a tracker missing here
	// has not answered yet.
	tasks        map[tracker.Source][]tracker.Task
	taskBusy     map[tracker.Source]bool   // a poll of the tracker is running
	taskErr      map[tracker.Source]string // the tracker's last error, shown once
	agents       []herdr.Agent
	byName       map[string]herdr.Agent
	limits       []omp.Limit
	gpt          []omp.Account
	gptErr       string
	gptLoaded    bool // the first answer arrived
	stats        *usage.Stats
	sys          *system.Stats // machine CPU and memory; nil until the first reading
	sysErr       bool          // the last reading failed; its error was shown once
	watches      state.Watches
	queue        state.Queue       // review PRs waiting for the running review to finish
	front        state.QueueFront  // queued PRs put first (moveQueued)
	seen         state.SeenReviews // review requests already listed; reviews.auto_queue queues new ones
	queueMissing string
	manualQueue  map[string]bool
	// queueAfter is the earliest time the queue may pick its next review.
	queueAfter time.Time
	modes      state.Modes // review PR key → "autopilot"; others are copilot
	latest     string      // a newer cutie release than this build, e.g. v0.3.0
	// inflight marks PR and issue keys with an agent start or prompt running.
	inflight map[string]bool
	// started holds when each agent herdr started that the agent list has not shown yet.
	started map[string]time.Time
	events  []Event

	tail    []string // output of the selected row's agent
	tailFor string   // agent name the tail belongs to

	// view state
	tab                 int // tabMine, tabReview, tabIssues, tabClickUp or tabLinear
	grouped             bool
	byUser              bool // Review tab: group by PR author instead of repo
	sort                sortMode
	hideBots            bool
	hideDrafts          bool
	collapsed           map[string]bool // "tab/repo"
	filter              string
	mode                inputMode
	input               textinput.Model
	help                bool
	narrowDetail        bool
	detailOffset        int
	flowerFrame         bool
	logoFrame           int
	flowerPulseUntil    time.Time
	history             bool
	historyCursor       int
	actions             bool
	usageView           bool
	linkMode            bool
	linkCursor          int
	pendingURL          string
	githubErr           string
	confirmClone        string
	cloneApproved       string
	readiness           *github.Readiness
	readinessFocus      string // PR and commit the details belong to
	readinessToken      string
	readinessLoading    bool
	readinessError      string
	readinessCancel     context.CancelFunc
	approvePrompt       *approvalPrompt
	approvalPending     map[string]bool
	approvalNotice      string
	approvalNoticeKey   string
	approvalNoticeUntil time.Time
	demoApprovals       map[string]string
	taskUpdated         map[tracker.Source]time.Time
	savedAt             time.Time                    // when the saved PRs on screen were fetched; zero without any
	savedTasks          map[tracker.Source]bool      // trackers whose tasks are still the saved ones
	details             map[string]*github.Readiness // complete PR details by readinessFocus

	cursor    int
	offset    int
	width     int
	height    int
	loading   bool
	refreshed time.Time
	status    string
	statusErr bool
	statusAt  time.Time
	paused    bool      // watchers paused by the spending guard
	agentBusy bool      // an agent poll is running (it owns the cost meter)
	watchedAt time.Time // last watcher run
	sizes     state.Sizes
	drag      border // the border being dragged with the mouse
	// agentSel is the agentID highlighted in the Agents panel, "" while the keys act on
	// the list; agentsOffset is how far the panel is scrolled.
	agentSel     string
	agentsOffset int
	// confirmClose is the agent awaiting a second `x` to close its pane.
	confirmClose herdr.Agent
	// pick is the open repo picker; lastRepo is the repo last picked per ClickUp list or
	// Linear team (pickKey), offered first next time.
	pick     *picker
	lastRepo map[string]string
}

func newModel(cfg config.Config, ps agents.Prompts, w state.Watches, q state.Queue, f state.QueueFront, md state.Modes, s state.Sizes, seen state.SeenReviews) model {
	in := textinput.New()
	in.Prompt = ""
	m := model{
		cfg: cfg, prompts: ps, be: newBackend(cfg), watches: w, queue: q, front: f, modes: md, sizes: s, seen: seen,
		approvalPending: map[string]bool{},
		demoApprovals:   map[string]string{},
		inflight:        map[string]bool{}, started: map[string]time.Time{}, byName: map[string]herdr.Agent{}, collapsed: map[string]bool{},
		manualQueue: map[string]bool{},
		tasks:       map[tracker.Source][]tracker.Task{}, taskBusy: map[tracker.Source]bool{}, taskErr: map[tracker.Source]string{},
		taskUpdated: map[tracker.Source]time.Time{},
		lastRepo:    map[string]string{},
		grouped:     true, byUser: true, hideBots: true, loading: true, input: in,
	}
	if cfg.Demo { // never show or overwrite the user's real watches, queue and modes
		m.sizes = state.DefaultSizes()
		mine, _ := demoPRs()
		m.watches = state.Watches{mine[0].Key(): agents.Baseline(mine[0]), mine[1].Key(): agents.Baseline(mine[1])}
		m.queue = nil
		m.modes = state.Modes{}      // every review starts on copilot; m shows the switch
		m.seen = state.SeenReviews{} // so the demo's first list is only recorded
		m.events = demoEvents()
	}
	s0 := m.be.Saved()
	m.savedAt, m.savedTasks, m.details = s0.at, map[tracker.Source]bool{}, s0.details
	m.login, m.mine, m.review, m.issues = s0.prs.Login, s0.prs.Mine, s0.prs.Review, s0.prs.Issues
	for src, ts := range s0.tasks {
		m.tasks[src], m.savedTasks[src] = ts, true
	}
	if m.details == nil {
		m.details = map[string]*github.Readiness{}
	}
	return m
}

// modeFor is PR p's review mode: copilot unless you switched it to autopilot while
// reviews.autopilot is on.
func (m model) modeFor(p github.PR) agents.ReviewMode {
	if m.cfg.Autopilot && agents.ReviewMode(m.modes[p.Key()]) == agents.Autopilot {
		return agents.Autopilot
	}
	return agents.Copilot
}

// toggleMode switches the selected review PR between copilot and autopilot, queued or
// not. A live review agent, even one mid-review, is told at once; herdr only refuses
// an agent that is waiting on a question of its own.
func (m model) toggleMode() (model, tea.Cmd) {
	p := m.selectedPR()
	if p == nil || p.Mine {
		m.setStatus("review mode is for PRs you review; your own PRs and issues never post", false)
		return m, nil
	}
	if !m.cfg.Autopilot {
		m.setStatus("autopilot is off (reviews.autopilot in the config); reviews wait for your OK", false)
		return m, nil
	}
	next := agents.Autopilot
	if m.modeFor(*p) == agents.Autopilot {
		next = agents.Copilot
		delete(m.modes, p.Key())
	} else {
		m.modes[p.Key()] = string(next)
	}
	what := map[agents.ReviewMode]string{
		agents.Autopilot: "posts its review with a verdict and opens follow-up issues by itself",
		agents.Copilot:   "drafts the review and follow-up issues and waits for your OK",
	}[next]
	m.addEvents(Event{At: time.Now(), Kind: EventInfo, Text: fmt.Sprintf("%s → %s", ref(*p), next), Key: p.Key()})
	name, a, live := m.agentFor(*p)
	if !live {
		m.save("review modes", m.modes.Save, fmt.Sprintf("#%d → %s: its reviewer %s", p.Number, next, what))
		return m, nil
	}
	m.save("review modes", m.modes.Save, "")
	if a.Status == "blocked" {
		m.setStatus(fmt.Sprintf("#%d → %s, but %s is waiting for you: answer it in its pane, then press m twice to tell it", p.Number, next, name), true)
		return m, nil
	}
	m.setStatus(fmt.Sprintf("telling %s: %s…", name, next), false)
	return m, m.promptCmd(p.Key(), name, agents.ModeChange(next), fmt.Sprintf("%s switched to %s", name, next))
}

// tellCopilot runs on each agent list while reviews.autopilot is off. A live review agent
// whose PR is saved as autopilot was told autopilot while the gate was on, so it is told
// copilot now. The saved mode is dropped only when the notice lands (dispatchMsg), so a
// blocked agent, which herdr does not prompt, a PR with a start or prompt on its way, and
// a notice herdr refuses are all told on a later list.
func (m *model) tellCopilot() []tea.Cmd {
	if m.cfg.Autopilot {
		return nil
	}
	var cmds []tea.Cmd
	for _, p := range m.review {
		name, a, live := m.agentFor(p)
		if !live || a.Status == "blocked" || m.inflight[p.Key()] || agents.ReviewMode(m.modes[p.Key()]) != agents.Autopilot {
			continue
		}
		key, be := p.Key(), m.be
		m.inflight[key] = true
		cmds = append(cmds, func() tea.Msg {
			err := be.Prompt(name, agents.ModeChange(agents.Copilot))
			if err != nil {
				err = fmt.Errorf("telling %s copilot (reviews.autopilot is off): %w; it may still post on autopilot, so tell it in its pane", name, err)
			}
			return dispatchMsg{key: key, note: "told " + name + " copilot: reviews.autopilot is off", err: err, copilot: true}
		})
	}
	return cmds
}

// seenFor is how long cutie keeps a review request it no longer lists, so a PR that
// drops out of a list for a while does not come back as a new request.
const seenFor = 7 * 24 * time.Hour

// autoQueue records the review requests in this list and, with reviews.auto_queue on,
// queues each new one from a reviews.priority person that names you, and watches it. A
// request is new when cutie has not listed it, or has listed it with an earlier request
// (a later re-request), including one that arrived while cutie was closed. a takes it out until
// its author asks again. A request to your team only lists. The first list cutie gets
// for an account and search scope is only recorded, so a backlog does not start a burst.
func (m *model) autoQueue() {
	scope, now, added := m.cfg.SearchScope(), time.Now(), false
	first := m.seen.Reviews == nil || m.seen.Login != m.login || m.seen.Scope != scope
	next := state.SeenReviews{Login: m.login, Scope: scope, Reviews: map[string]state.Seen{}}
	for _, p := range m.review {
		request := agents.Baseline(p)
		was, listed := m.seen.Reviews[p.Key()]
		if request == "" { // was is empty when the PR was not listed
			// Listed as reviewed or to review, the PR keeps its last re-request, as a
			// watch keeps its baseline: it lists that way when the requested search misses
			// it for a poll, or when your review falls out of the reviews GitHub returns.
			request = was.Request
		}
		next.Reviews[p.Key()] = state.Seen{Request: request}
		if first || listed && was.Request == request || !m.cfg.AutoQueue || !m.isPriority(p) ||
			!p.Status.Actionable() || !asks(p, m.login) || m.queuePos(p.Key()) != 0 {
			continue
		}
		m.queue = append(m.queue, p.Key())
		m.orderQueue()
		m.watches[p.Key()] = request
		added = true
		m.addEvents(Event{At: now, Kind: EventInfo, Text: fmt.Sprintf("auto-queued %s from @%s (%s)", ref(p), p.Author, m.queuedNote(p)), Key: p.Key()})
	}
	for k, s := range m.seen.Reviews {
		if _, ok := next.Reviews[k]; ok || first {
			continue
		}
		if s.Missing.IsZero() {
			s.Missing = now
		}
		if now.Sub(s.Missing) < seenFor {
			next.Reviews[k] = s
		}
	}
	if added {
		m.saveQueue("")
		m.save("watches", m.watches.Save, "")
	}
	if !reflect.DeepEqual(next, m.seen) {
		m.seen = next
		m.save("the review list", m.seen.Save, "")
	}
}

// asks reports whether GitHub lists login itself, not one of its teams, as a reviewer
// p still waits on.
func asks(p github.PR, login string) bool {
	for _, r := range p.Reviewers {
		if r.State == "REQUESTED" && r.Login == login { // both come from GitHub as spelled there
			return true
		}
	}
	return false
}

// pruneModes forgets the modes of PRs that are no longer open.
func (m *model) pruneModes() {
	open := map[string]bool{}
	for _, p := range m.review {
		open[p.Key()] = true
	}
	changed := false
	for k := range m.modes {
		if !open[k] {
			delete(m.modes, k)
			changed = true
		}
	}
	if changed {
		m.save("review modes", m.modes.Save, "")
	}
}

// Init loads everything once and starts one tick loop per data source. Ticks are only
// rescheduled by their own handler, so manual refreshes never add loops. System stats
// wait for their first tick: CPU use is averaged since the previous reading. With
// updates.check off the release loop never starts, so no release is ever looked up.
func (m model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.fetchPRs(), m.fetchLimits(), m.fetchGPT(), m.fetchStats(),
		func() tea.Msg { return agentTickMsg{} },
		m.tick(ghTickMsg{}), m.tick(limitTickMsg{}), m.tick(statsTickMsg{}), m.tick(systemTickMsg{})}
	if m.cfg.UpdateCheck {
		cmds = append(cmds, m.fetchRelease(), m.tick(releaseTickMsg{}))
	}
	if !m.cfg.NoAnimation {
		cmds = append(cmds, m.tick(flowerTickMsg{}))
	}
	if len(m.sources()) > 0 {
		cmds = append(cmds, m.fetchTasks(), m.tick(taskTickMsg{}))
	}
	return tea.Batch(cmds...)
}

func (m model) tick(msg tea.Msg) tea.Cmd {
	d := agentPollInterval
	switch msg.(type) {
	case ghTickMsg, taskTickMsg:
		d = m.cfg.Interval
	case limitTickMsg:
		d = limitPollInterval
	case statsTickMsg:
		d = statsPollInterval
	case systemTickMsg:
		d = systemPollInterval
	case releaseTickMsg:
		d = releasePollInterval
	case flowerTickMsg:
		d = 900 * time.Millisecond
	}
	return tea.Tick(d, func(time.Time) tea.Msg { return msg })
}

// fetchPRs polls GitHub. Callers set m.loading first and never start a second poll
// while one runs, so the fetcher's cache needs no lock.
func (m model) fetchPRs() tea.Cmd {
	be := m.be
	return func() tea.Msg {
		snap, err := be.Snapshot()
		return prsMsg{snap, err}
	}
}

// rateLow reports whether polling should wait for the GitHub budget to reset.
// The reserve leaves room for gh calls from your agents.
func (m model) rateLow() bool {
	return m.rate.Limit > 0 && m.rate.Remaining < 300 && time.Now().Before(m.rate.ResetAt)
}

// fetchAgents lists agents with their session costs. Only the agent tick runs it, and
// never while a poll is in flight, so the cost meter needs no lock.
func (m model) fetchAgents() tea.Cmd {
	be := m.be
	return func() tea.Msg {
		list, err := be.Agents()
		return agentsMsg{list, err}
	}
}

// tailCmd reads the selected row's agent output, if it has a live agent.
func (m model) tailCmd() tea.Cmd {
	w, ok := m.selectedWork()
	if !ok {
		return nil
	}
	name := w.agent
	if _, live := m.byName[name]; !live {
		return nil
	}
	be := m.be
	return func() tea.Msg {
		lines, err := be.Tail(name, tailLines)
		if err != nil {
			lines = []string{err.Error()}
		}
		return tailMsg{name, lines}
	}
}

// readsLimits says whether plan limits are read: from omp, when usage.limits is "omp"
// and omp is installed. The spending guard pauses on the 5 hour limit, so without them
// it never fires.
func (m model) readsLimits() bool {
	return m.cfg.Limits == config.LimitsOmp && m.cfg.HasOmp
}

// fetchLimits and fetchStats return nil when their source is off or missing; tea.Batch
// skips nil commands.
func (m model) fetchLimits() tea.Cmd {
	if !m.readsLimits() {
		return nil
	}
	be := m.be
	return func() tea.Msg {
		l, err := be.Limits()
		return limitsMsg{l, err}
	}
}

func (m model) fetchStats() tea.Cmd {
	if m.cfg.Spend == config.SpendNone || m.cfg.Spend == config.SpendOmp && !m.cfg.HasOmp {
		return nil
	}
	be := m.be
	return func() tea.Msg {
		s, err := be.Stats()
		return statsMsg{s, err}
	}
}

func (m model) fetchGPT() tea.Cmd {
	be := m.be
	return func() tea.Msg {
		a, err := be.GPT()
		return gptMsg{a, err}
	}
}

func (m model) fetchSystem() tea.Cmd {
	be := m.be
	return func() tea.Msg {
		s, err := be.System()
		return systemMsg{s, err}
	}
}

func (m model) fetchRelease() tea.Cmd {
	be := m.be
	return func() tea.Msg {
		tag, err := be.LatestRelease()
		if err != nil {
			tag = ""
		}
		return releaseMsg{tag}
	}
}

func (m *model) setStatus(s string, isErr bool) {
	m.status, m.statusErr, m.statusAt = s, isErr, time.Now()
}

func (m *model) addEvents(evs ...Event) {
	m.events = append(evs, m.events...)
	for _, e := range evs {
		if e.Kind == EventGood {
			m.flowerPulseUntil = time.Now().Add(2 * time.Second)
			break
		}
	}
	if len(evs) > 0 && !m.statusErr {
		m.setStatus(evs[0].Text, false)
	}
	if len(m.events) > maxEvents {
		m.events = m.events[:maxEvents]
	}
}

// cloneFor finds repo's clone and the configured folder it is in (see clones.Find).
// Demo mode has no clones.
func (m model) cloneFor(repo string) (string, config.Folder, error) {
	if m.cfg.Demo {
		return "", config.Folder{}, nil
	}
	return clones.Find(m.cfg.Folders, repo)
}

// cloneRoot is the folder a missing clone is made in: the first configured one.
func (m model) cloneRoot() config.Folder {
	if len(m.cfg.Folders) == 0 { // only in tests: Load always sets one
		return config.Folder{}
	}
	return m.cfg.Folders[0]
}

// repoDir is repo's clone, for the callers that only ask whether there is one (see
// cloneFor).
func (m model) repoDir(repo, _ string) (string, error) {
	dir, _, err := m.cloneFor(repo)
	return dir, err
}

// ---- list items ----

const (
	tabMine = iota
	tabReview
	tabIssues
	tabClickUp
	tabLinear
)

// item is one list row: a group header, a PR, an issue or a task.
type item struct {
	header bool
	repo   string // the group: a repo (owner/name), "@author", a ClickUp list or a Linear team
	label  string // how the group is named on screen (see repoLabels)
	count  int
	pr     *github.PR
	issue  *github.Issue
	task   *tracker.Task
	depth  int // stack depth inside a repo group, or subtask depth
	subs   int // a task's listed subtasks
}

// work is what an agent works on, a PR, an issue or a task, as the agent actions need it.
// A task's repo is set when its agent starts, from CUTIE_REPO_MAP or the picker.
type work struct {
	key, url, repo, repoName string
	agent, tab               string // herdr agent name and tab label
	label                    string // how messages name it: "#412", "ENG-123"
}

func prWork(p github.PR) work {
	return work{p.Key(), p.URL, p.Repo, p.RepoName, agents.Name(p), agents.TabLabel(p), fmt.Sprintf("#%d", p.Number)}
}

func issueWork(i github.Issue) work {
	return work{i.Key(), i.URL, i.Repo, i.RepoName, agents.IssueName(i), agents.IssueTabLabel(i), fmt.Sprintf("#%d", i.Number)}
}

// work is the row's PR, issue or task; group headers have none.
func (it item) work() (work, bool) {
	switch {
	case it.pr != nil:
		return prWork(*it.pr), true
	case it.issue != nil:
		return issueWork(*it.issue), true
	case it.task != nil:
		return taskWork(*it.task), true
	}
	return work{}, false
}

func (m model) collapseKey(repo string) string { return fmt.Sprintf("%d/%s", m.tab, repo) }

// groupByUser reports whether the PR list is grouped by author rather than repo.
func (m model) groupByUser() bool { return m.grouped && m.byUser && m.tab == tabReview }

// groupKey is the header a PR sits under: "@author" or the repo as owner/name, which
// repoLabels shows by its short name unless two repos share it.
func (m model) groupKey(p github.PR) string {
	if m.groupByUser() {
		return "@" + p.Author
	}
	return p.Repo
}

func (m model) visiblePRs() []github.PR {
	src := m.mine
	if m.tab == tabReview {
		src = m.review
	}
	f := strings.ToLower(m.filter)
	var out []github.PR
	for _, p := range src {
		if m.hideBots && p.IsBot || m.hideDrafts && p.IsDraft {
			continue
		}
		if f != "" && !strings.Contains(strings.ToLower(fmt.Sprintf("%s #%d %s @%s %s", p.Repo, p.Number, p.Title, p.Author, p.Status.Label())), f) {
			continue
		}
		out = append(out, p)
	}
	m.sortPRs(out)
	return out
}

func (m model) hiddenCount() int {
	if m.tab != tabMine && m.tab != tabReview {
		return 0 // bots and drafts are PR filters
	}
	src := m.mine
	if m.tab == tabReview {
		src = m.review
	}
	n := 0
	for _, p := range src {
		if m.hideBots && p.IsBot || m.hideDrafts && p.IsDraft {
			n++
		}
	}
	return n
}

func (m model) sortPRs(prs []github.PR) {
	sort.SliceStable(prs, func(i, j int) bool {
		a, b := prs[i], prs[j]
		switch m.sort {
		case sortUpdated:
			return a.UpdatedAt.After(b.UpdatedAt)
		case sortWaiting:
			return a.LastCommit.Before(b.LastCommit)
		}
		if a.Status.Urgency() != b.Status.Urgency() {
			return a.Status.Urgency() < b.Status.Urgency()
		}
		if pa, pb := m.isPriority(a), m.isPriority(b); pa != pb {
			return pa
		}
		return a.UpdatedAt.After(b.UpdatedAt)
	})
}

// isPriority says whether p is a PR you review opened by someone in reviews.priority.
// GitHub user names ignore case. The pointer receiver keeps a sort, which asks twice per
// comparison, from copying the model each time.
func (m *model) isPriority(p github.PR) bool {
	return !p.Mine && m.priorityAuthor(p.Author)
}

// priorityAuthor says whether login is in reviews.priority.
func (m *model) priorityAuthor(login string) bool {
	return slices.ContainsFunc(m.cfg.Priority, func(name string) bool { return strings.EqualFold(name, login) })
}

// longLived are shared branches that release PRs come from; PRs targeting them are
// never shown as stacked.
var longLived = map[string]bool{
	"main": true, "master": true, "staging": true, "development": true, "develop": true,
	"dev": true, "production": true, "prod": true, "release": true,
}

// items is the list as displayed: repo headers (when grouped) and PRs, with stacked
// PRs (base branch = another listed PR's branch) indented under their parent. Groups
// with an agent on one of their PRs come first, and inside a group so do those PRs, taken
// out of their stack when the PR they build on has no agent; the rest keep their name
// order and the sort.
func (m model) items() []item {
	if m.tab == tabIssues {
		return m.issueItems()
	}
	if src, ok := tabSource(m.tab); ok {
		return m.taskItems(src)
	}
	prs := m.visiblePRs()
	byRepo := map[string][]*github.PR{}
	var repos []string
	for i := range prs {
		r := m.groupKey(prs[i])
		if _, ok := byRepo[r]; !ok {
			repos = append(repos, r)
		}
		byRepo[r] = append(byRepo[r], &prs[i])
	}
	labels := repoLabels(repos)
	if !m.grouped {
		out := make([]item, len(prs))
		for i := range prs {
			out[i] = item{repo: prs[i].Repo, label: labels[prs[i].Repo], pr: &prs[i]}
		}
		return out
	}
	sortRepos(repos, labels)
	busyGroup := map[string]bool{}
	for _, r := range repos {
		busyGroup[r] = slices.ContainsFunc(byRepo[r], func(p *github.PR) bool { return m.busy(*p) })
	}
	sort.SliceStable(repos, func(i, j int) bool { return busyGroup[repos[i]] && !busyGroup[repos[j]] })
	var out []item
	for _, r := range repos {
		group := byRepo[r]
		out = append(out, item{header: true, repo: r, label: labels[r], count: len(group)})
		if m.collapsed[m.collapseKey(r)] {
			continue
		}
		var active, rest []*github.PR
		for _, p := range group {
			if m.busy(*p) {
				active = append(active, p)
			} else {
				rest = append(rest, p)
			}
		}
		out = append(append(out, stacked(r, labels[r], active)...), stacked(r, labels[r], rest)...)
	}
	if m.groupByUser() { // the header names the author; each row names its repo as a repo header would
		seen := map[string]bool{}
		var rs []string
		for _, p := range prs {
			if !seen[p.Repo] {
				seen[p.Repo] = true
				rs = append(rs, p.Repo)
			}
		}
		names := repoLabels(rs)
		for i := range out {
			if !out[i].header {
				out[i].label = names[out[i].pr.Repo]
			}
		}
	}
	return out
}

// stacked is the PRs of group repo, named label, in their order, each followed by the ones
// built on it.
func stacked(repo, label string, prs []*github.PR) []item {
	branch := map[string]*github.PR{}
	for _, p := range prs {
		branch[p.Branch] = p
	}
	children := map[string][]*github.PR{}
	var roots []*github.PR
	for _, p := range prs {
		// A stack is the same author's PR built on another of their PR branches; a PR
		// that merely targets a shared branch (staging) is not stacked on its release PR.
		if parent, ok := branch[p.Base]; ok && parent != p && parent.Author == p.Author && !longLived[parent.Branch] {
			children[parent.Branch] = append(children[parent.Branch], p)
		} else {
			roots = append(roots, p)
		}
	}
	var out []item
	seen := map[*github.PR]bool{}
	var walk func(p *github.PR, depth int)
	walk = func(p *github.PR, depth int) {
		if seen[p] { // a branch cycle cannot happen on GitHub, but never loop
			return
		}
		seen[p] = true
		out = append(out, item{repo: repo, label: label, pr: p, depth: depth})
		for _, c := range children[p.Branch] {
			walk(c, depth+1)
		}
	}
	for _, p := range roots {
		walk(p, 0)
	}
	return out
}

// visibleIssues is the Issues tab after the filter, newest activity first (oldest
// first when sorting by waiting).
func (m model) visibleIssues() []github.Issue {
	f := strings.ToLower(m.filter)
	var out []github.Issue
	for _, i := range m.issues {
		if f != "" && !strings.Contains(strings.ToLower(fmt.Sprintf("%s #%d %s @%s %s", i.Repo, i.Number, i.Title, i.Author, strings.Join(i.Labels, " "))), f) {
			continue
		}
		out = append(out, i)
	}
	sort.SliceStable(out, func(a, b int) bool {
		if m.sort == sortWaiting {
			return out[a].UpdatedAt.Before(out[b].UpdatedAt)
		}
		return out[a].UpdatedAt.After(out[b].UpdatedAt)
	})
	return out
}

// issueItems lists issues, under repo headers when grouped.
func (m model) issueItems() []item {
	is := m.visibleIssues()
	return m.groupRows(len(is), true, func(k int) string { return is[k].Repo }, func(k int) item { return item{issue: &is[k]} })
}

// groupRows lists n rows, under a header per group (groups in label order, rows in their
// order) when grouped, else as they come. group and row give row k's group and item.
// Repo groups are named by repoLabels, a repo by its short name unless two share it;
// other groups (a ClickUp list, a Linear team) by their own name.
func (m model) groupRows(n int, repos bool, group func(k int) string, row func(k int) item) []item {
	byGroup := map[string][]int{}
	var groups []string
	for k := range n {
		g := group(k)
		if _, ok := byGroup[g]; !ok {
			groups = append(groups, g)
		}
		byGroup[g] = append(byGroup[g], k)
	}
	labels := repoLabels(groups)
	if !repos {
		for _, g := range groups {
			labels[g] = g
		}
	}
	if !m.grouped {
		out := make([]item, n)
		for k := range n {
			out[k] = row(k)
			out[k].label = labels[group(k)]
		}
		return out
	}
	sortRepos(groups, labels)
	var out []item
	for _, g := range groups {
		out = append(out, item{header: true, repo: g, label: labels[g], count: len(byGroup[g])})
		if m.collapsed[m.collapseKey(g)] {
			continue
		}
		for _, k := range byGroup[g] {
			it := row(k)
			it.repo, it.label = g, labels[g]
			out = append(out, it)
		}
	}
	return out
}

// repoLabels names each repo (owner/name) by its short name, or by owner/name when
// another of repos has the same short name, so a personal "docs" and a work "docs"
// read differently.
func repoLabels(repos []string) map[string]string {
	short := func(r string) string { return r[strings.LastIndex(r, "/")+1:] }
	count := map[string]int{}
	for _, r := range repos {
		count[short(r)]++
	}
	labels := make(map[string]string, len(repos))
	for _, r := range repos {
		labels[r] = short(r)
		if count[short(r)] > 1 {
			labels[r] = r
		}
	}
	return labels
}

// sortRepos orders repo groups by label. Labels from repoLabels never tie: a short
// name is used only when no other repo has it, and owner/name always holds a slash.
func sortRepos(repos []string, labels map[string]string) {
	sort.Slice(repos, func(i, j int) bool { return labels[repos[i]] < labels[repos[j]] })
}

func (m model) selectedItem() *item {
	its := m.items()
	if m.cursor < 0 || m.cursor >= len(its) {
		return nil
	}
	return &its[m.cursor]
}

func (m model) selectedPR() *github.PR {
	if it := m.selectedItem(); it != nil {
		return it.pr
	}
	return nil
}

// selectedWork is the selected row's PR or issue.
func (m model) selectedWork() (work, bool) {
	if it := m.selectedItem(); it != nil {
		return it.work()
	}
	return work{}, false
}

// allPRs is both sections, for watchers and change detection.
func (m model) allPRs() []github.PR {
	out := make([]github.PR, 0, len(m.mine)+len(m.review))
	out = append(out, m.mine...)
	return append(out, m.review...)
}

// ---- agents ----

// agentFor is the herdr agent name cutie uses for p, and that agent if it is live.
func (m model) agentFor(p github.PR) (string, herdr.Agent, bool) {
	name := agents.Name(p)
	a, live := m.byName[name]
	return name, a, live
}

// busy reports whether an agent is on p: starting, working or waiting for you.
func (m model) busy(p github.PR) bool {
	w := prWork(p)
	if a, ok := m.byName[w.agent]; ok {
		return a.Status == "working" || a.Status == "blocked"
	}
	return m.inflight[w.key]
}

// startCmd finds or creates the PR's pane and starts an agent there with the start prompt.
func (m model) startCmd(p github.PR, note string) tea.Cmd {
	prompt, err := m.prompts.Start(p, m.workDir(p.Repo), m.modeFor(p))
	return m.startWorkCmd(prWork(p), prompt, err, note)
}

// workDir is the clone repo's agent works in, for its prompt to name: the one cloneFor
// finds, else where clone-on-confirm would make it (clone.Target creates nothing), else
// "" (demo mode). Without a clone, the start fails in startWorkCmd unless one was
// approved, so the prompt names a path only an agent that starts there reads.
func (m model) workDir(repo string) string {
	if dir, _, err := m.cloneFor(repo); err == nil {
		return dir
	}
	if owner, name, err := clone.ParseRepo(repo); err == nil {
		if dir, err := clone.Target(m.cloneRoot().Path, owner, name); err == nil {
			return dir
		}
	}
	return ""
}

// startWorkCmd finds or creates w's pane in its repo workspace and starts an agent
// there with prompt. The pane opens in w's clone (see cloneFor), or at the folder's top
// when the folder says start_in = "folder"; the folder also picks the agent and its
// arguments. With no clone yet, one you approved is made first, in the first folder.
func (m model) startWorkCmd(w work, prompt string, promptErr error, note string) tea.Cmd {
	dir, folder, dirErr := m.cloneFor(w.repo)
	approved, first := m.cloneApproved == w.key, m.cloneRoot()
	if dirErr != nil && approved {
		folder = first
	}
	kind, args := m.cfg.AgentFor(folder)
	be := m.be
	return func() tea.Msg {
		err := promptErr
		if err == nil && dirErr != nil && approved {
			workflow := clone.Workflow{Runner: clone.HerdrRunner{Kind: kind, Args: args}}
			dir, err = workflow.Clone(context.Background(), first.Path, w.repo)
		} else if err == nil {
			err = dirErr
		}
		at := dir
		if folder.StartIn == config.StartInFolder {
			at = folder.Path
		}
		if err == nil {
			err = be.Start(w.repo, w.tab, at, w.agent, kind, prompt, args)
		}
		return dispatchMsg{key: w.key, note: note, err: err, started: w.agent}
	}
}

// followUpCmd sends the PR's live agent the follow-up prompt.
func (m model) followUpCmd(p github.PR, name, note string) tea.Cmd {
	dir, _, _ := m.cloneFor(p.Repo) // a missing clone only leaves {{.Dir}} empty
	prompt, err := m.prompts.FollowUp(p, dir, m.modeFor(p))
	if err != nil {
		return func() tea.Msg { return dispatchMsg{key: p.Key(), err: err} }
	}
	return m.promptCmd(p.Key(), name, prompt, note)
}

func (m model) promptCmd(key, name, prompt, note string) tea.Cmd {
	be := m.be
	return func() tea.Msg {
		return dispatchMsg{key: key, note: note, err: be.Prompt(name, prompt)}
	}
}

func (m model) notifyCmd(title, body string) tea.Cmd {
	be := m.be
	return func() tea.Msg {
		_ = be.Notify(title, body) // a missed notification is not worth an error line
		return nil
	}
}

// fiveHour is the 5 hour window the spending guard watches. With several Claude accounts
// logged in, it is the one with the most room left, since agents can still run on it.
func (m model) fiveHour() (omp.Limit, bool) {
	var best omp.Limit
	found := false
	for _, l := range m.limits {
		if l.Window == "5h" && (!found || l.Used < best.Used) {
			best, found = l, true
		}
	}
	return best, found
}

// runWatchers wakes or starts agents for watched PRs with new activity. A watch whose
// agent is busy, or that the spending guard holds back, keeps its baseline and is
// retried on the next refresh.
func (m *model) runWatchers() []tea.Cmd {
	var cmds []tea.Cmd
	open := map[string]bool{}
	changed := false
	checked, quiet, waiting, held, queued, capped := 0, 0, 0, 0, 0, 0
	running := m.ownAgents()
	for _, p := range m.allPRs() {
		open[p.Key()] = true
		baseline, watched := m.watches[p.Key()]
		if !watched {
			continue
		}
		checked++
		if m.inflight[p.Key()] || !agents.Triggered(p, baseline) {
			quiet++
			continue
		}
		// A re-request on a PR you review joins the review queue, which runs reviews
		// one at a time; the new baseline marks this re-request as handled.
		if !p.Mine {
			if m.queuePos(p.Key()) == 0 {
				m.queue = append(m.queue, p.Key())
				m.orderQueue()
				m.saveQueue("")
				m.addEvents(Event{At: time.Now(), Kind: EventInfo, Text: fmt.Sprintf("watcher queued %s (%s)", ref(p), m.queuedNote(p)), Key: p.Key()})
			}
			queued++
			m.watches[p.Key()] = agents.Baseline(p)
			changed = true
			continue
		}
		if m.paused {
			held++
			continue
		}
		name, a, live := m.agentFor(p)
		switch {
		case live && (a.Status == "working" || a.Status == "blocked"):
			waiting++
			continue
		case live:
			cmds = append(cmds, m.followUpCmd(p, name, "watcher woke "+name))
		case m.cfg.MaxAgents > 0 && running >= m.cfg.MaxAgents:
			capped++ // keeps its baseline: started on a later run, once an agent has closed
			continue
		default:
			running++
			cmds = append(cmds, m.startCmd(p, "watcher started "+name))
		}
		m.addEvents(Event{At: time.Now(), Kind: EventInfo, Text: "watcher → " + name + " for " + ref(p), Key: p.Key()})
		if p.Mine {
			cmds = append(cmds, m.notifyCmd("cutie: new feedback", ref(p)+": "+p.Title))
		}
		m.inflight[p.Key()] = true
		m.watches[p.Key()] = agents.Baseline(p)
		changed = true
	}
	// Every run leaves a line, so a check that finds nothing is visible too.
	if checked > 0 {
		parts := []string{fmt.Sprintf("watchers checked %d PR(s)", checked)}
		if fired := checked - quiet - waiting - held - queued - capped; fired > 0 {
			parts = append(parts, fmt.Sprintf("%d woken", fired))
		}
		if queued > 0 {
			parts = append(parts, fmt.Sprintf("%d sent to the review queue", queued))
		}
		if quiet > 0 {
			parts = append(parts, fmt.Sprintf("%d with nothing new from reviewers", quiet))
		}
		if waiting > 0 {
			parts = append(parts, fmt.Sprintf("%d waiting for a busy agent", waiting))
		}
		if held > 0 {
			parts = append(parts, fmt.Sprintf("%d held by the spending guard", held))
		}
		if capped > 0 {
			parts = append(parts, fmt.Sprintf("%d waiting: %d agents already running (agents.max_running)", capped, m.cfg.MaxAgents))
		}
		m.addEvents(Event{At: time.Now(), Kind: EventInfo, Text: strings.Join(parts, " · ")})
	}
	for k := range m.watches {
		if !open[k] { // merged or closed
			delete(m.watches, k)
			changed = true
		}
	}
	if changed {
		m.save("watches", m.watches.Save, "")
	}
	return cmds
}

// ownAgents counts the agents cutie runs: live agents with cutie's names, starts still
// on their way, and agents started less than startGrace ago that the agent list does not
// show yet. Agents you opened yourself do not count against the cap.
func (m model) ownAgents() int {
	n := 0
	for name := range m.byName {
		if agents.IsOwn(name) {
			n++
		}
	}
	// started holds only agents the list does not show: a start already listed is not
	// recorded, and each agent list drops the names it shows.
	for _, at := range m.started {
		if time.Since(at) < startGrace {
			n++
		}
	}
	for _, p := range m.allPRs() {
		if _, live := m.byName[agents.Name(p)]; m.inflight[p.Key()] && !live {
			n++
		}
	}
	for _, i := range m.issues {
		if _, live := m.byName[agents.IssueName(i)]; m.inflight[i.Key()] && !live {
			n++
		}
	}
	for _, ts := range m.tasks {
		for _, t := range ts {
			if _, live := m.byName[agents.TaskName(t)]; m.inflight[t.Key()] && !live {
				n++
			}
		}
	}
	return n
}

// queueHold says why the review queue cannot start its next review now, or "" when it
// can: reviews run one at a time, so it waits for any review agent that is starting,
// working or waiting for you, then while cutie's agents number agents.max_running (idle
// ones too: a finished copilot draft stays open until you OK it) and the next review
// would start a new agent, then for queueSettle, and holds under the spending guard.
func (m model) queueHold() string {
	switch {
	case m.refreshed.IsZero():
		return "loading"
	case m.paused:
		return "held by the spending guard"
	}
	if len(m.approvalPending) > 0 {
		return "submitting approval"
	}
	for _, p := range m.review {
		if m.inflight[p.Key()] {
			return "starting " + agents.Name(p)
		}
	}
	for _, a := range m.agents {
		if agents.IsReview(a.Name) && (a.Status == "working" || a.Status == "blocked") {
			return "waiting for " + a.Name + " (" + a.Status + ")"
		}
	}
	if n := m.ownAgents(); m.cfg.MaxAgents > 0 && n >= m.cfg.MaxAgents {
		// A review whose agent is open is prompted, as a watcher wakes an open agent on
		// your own PR: only a new agent waits for room.
		if p, ok := m.nextQueued(); ok {
			if _, _, live := m.agentFor(p); !live {
				return fmt.Sprintf("held: %d agents open (agents.max_running)", n)
			}
		}
	}
	if wait := time.Until(m.queueAfter); wait > 0 {
		return fmt.Sprintf("next in %ds", int(wait.Seconds())+1)
	}
	return ""
}

// nextQueued is the PR runQueue would pick next: the first queued PR that is still open
// and needs a review. ok is false when no queued PR does.
func (m model) nextQueued() (github.PR, bool) {
	for _, key := range m.queue {
		for _, p := range m.review {
			if p.Key() == key && p.Status.Actionable() {
				return p, true
			}
		}
	}
	return github.PR{}, false
}

// dropStarted takes PRs whose agent is already reviewing out of the queue: started from
// its row or by another cutie, the review must not run a second time.
func (m *model) dropStarted() {
	dirty := false
	for _, p := range m.review {
		pos := m.queuePos(p.Key())
		if name, a, live := m.agentFor(p); pos > 0 && live && a.Status == "working" {
			m.queue = append(m.queue[:pos-1:pos-1], m.queue[pos:]...)
			delete(m.front, p.Key())
			dirty = true
			m.addEvents(Event{At: time.Now(), Kind: EventInfo, Text: ref(p) + " left the review queue: " + name + " is already on it", Key: p.Key()})
		}
	}
	if dirty {
		m.saveQueue("")
	}
}

// runQueue starts the next queued review when queueHold allows it. Queued PRs that were
// merged, closed or no longer need a review leave the queue with a history event.
func (m *model) runQueue() tea.Cmd {
	if len(m.queue) == 0 || m.queueHold() != "" {
		return nil
	}
	byKey := map[string]github.PR{}
	for _, p := range m.review {
		byKey[p.Key()] = p
	}
	dirty := false
	defer func() {
		if dirty {
			m.saveQueue("")
		}
	}()
	for len(m.queue) > 0 {
		key := m.queue[0]
		p, ok := byKey[key]
		if !ok {
			m.queue = m.queue[1:]
			delete(m.front, key)
			dirty = true
			m.addEvents(Event{At: time.Now(), Kind: EventInfo, Text: key + " left the review queue: merged or closed", Key: key})
			continue
		}
		if !p.Status.Actionable() {
			m.queue = m.queue[1:]
			delete(m.front, key)
			dirty = true
			m.addEvents(Event{At: time.Now(), Kind: EventInfo, Text: ref(p) + " left the review queue: " + p.Status.Label(), Key: p.Key()})
			continue
		}
		name, _, live := m.agentFor(p)
		if !live && !m.cfg.Demo {
			if _, err := m.repoDir(p.Repo, p.RepoName); err != nil {
				if m.queueMissing != key {
					m.queueMissing = key
					m.setStatus("Review queue paused: open "+ref(p)+" and confirm cloning its repository", true)
				}
				return nil
			}
		}
		m.queue = m.queue[1:]
		delete(m.front, key)
		dirty = true
		m.queueMissing = ""
		note := fmt.Sprintf("review queue started %s (%d left)", name, len(m.queue))
		var cmd tea.Cmd
		switch {
		case !live:
			cmd = m.startCmd(p, note)
		case p.Status == github.StatusReRequested:
			cmd = m.followUpCmd(p, name, note)
		default: // an idle agent from an earlier session: hand it the review
			dir, _, _ := m.cloneFor(p.Repo) // a missing clone only leaves {{.Dir}} empty
			prompt, err := m.prompts.Start(p, dir, m.modeFor(p))
			if err != nil {
				return func() tea.Msg { return dispatchMsg{key: key, err: err} }
			}
			cmd = m.promptCmd(key, name, prompt, note)
		}
		m.inflight[key] = true
		return cmd
	}
	return nil
}

// toggleQueue adds the selected review PR to the review queue, or takes it out. It joins
// at the end, or, when its author is in reviews.priority, behind the priority PRs.
func (m model) toggleQueue() model {
	p, ok := m.selectedReview()
	if !ok {
		return m
	}
	for i, k := range m.queue {
		if k == p.Key() {
			m.queue = append(m.queue[:i:i], m.queue[i+1:]...)
			delete(m.front, k)
			m.saveQueue(fmt.Sprintf("took #%d out of the review queue", p.Number))
			return m
		}
	}
	if !m.actionable(p) {
		return m
	}
	m.queue = append(m.queue, p.Key())
	m.orderQueue()
	m.saveQueue(fmt.Sprintf("queued #%d for review (%s)", p.Number, m.queuedNote(p)))
	return m
}

// moveQueued moves the selected queued review one place earlier or later. < on the
// first one puts it first: marked ↑, it stays ahead of reviews.priority PRs queued
// later, which otherwise join ahead of everyone else's. A moved review takes the mark
// of the one it passes: up past a marked review it is put first too, down past an
// unmarked one it is no longer. The marked reviews stay together at the top, so
// orderQueue keeps the order you made.
func (m model) moveQueued(earlier bool) model {
	p := m.selectedPR()
	if p == nil {
		return m
	}
	i := m.queuePos(p.Key()) - 1
	j := i + 1
	if earlier {
		j = i - 1
	}
	switch {
	case i < 0:
	case earlier && i == 0:
		m.front[p.Key()] = true
		m.saveQueue(fmt.Sprintf("put #%d first: it stays ahead of reviews.priority PRs queued later", p.Number))
	case j < len(m.queue):
		m.queue[i], m.queue[j] = m.queue[j], m.queue[i]
		if m.front[m.queue[i]] {
			m.front[p.Key()] = true
		} else {
			delete(m.front, p.Key())
		}
		m.saveQueue("Review queue reordered")
	}
	return m
}

// selectedReview is the selected row's PR when it is one you review. On your own PRs and
// issues it says the queue is not for them; on a repo row, or no row, it does nothing.
func (m *model) selectedReview() (github.PR, bool) {
	it := m.selectedItem()
	if it == nil || it.header {
		return github.PR{}, false
	}
	if it.pr == nil || it.pr.Mine {
		m.setStatus("the queue is for PRs you review; enter starts an agent here", false)
		return github.PR{}, false
	}
	return *it.pr, true
}

// actionable says whether p has work for a review agent, and says so when it has none.
func (m *model) actionable(p github.PR) bool {
	if !p.Status.Actionable() {
		m.setStatus(fmt.Sprintf("#%d is %s: nothing for an agent to do", p.Number, p.Status.Label()), false)
	}
	return p.Status.Actionable()
}

// orderQueue puts the review queue in order: PRs put first, then PRs by people in
// reviews.priority, then the rest, each group in the order it joined. It first drops
// front marks whose PR has left the queue. It says whether anything changed.
func (m *model) orderQueue() bool {
	changed := false
	for k := range m.front {
		if !slices.Contains(m.queue, k) {
			delete(m.front, k)
			changed = true
		}
	}
	byKey := map[string]github.PR{}
	for _, p := range m.review {
		byKey[p.Key()] = p
	}
	rank := func(key string) int {
		switch {
		case m.front[key]:
			return 0
		case m.isPriority(byKey[key]):
			return 1
		}
		return 2
	}
	before := slices.Clone(m.queue)
	sort.SliceStable(m.queue, func(i, j int) bool { return rank(m.queue[i]) < rank(m.queue[j]) })
	return changed || !slices.Equal(before, m.queue)
}

// queuedNote says where p, just queued, stands: its place when its author is in
// reviews.priority, since it may join ahead of others; else the queue length, as it
// joined at the end.
func (m model) queuedNote(p github.PR) string {
	if m.isPriority(p) {
		return fmt.Sprintf("★ place %d of %d", m.queuePos(p.Key()), len(m.queue))
	}
	return fmt.Sprintf("%d in queue", len(m.queue))
}

// saveQueue writes the review queue and its front marks; ok is the status on success.
func (m *model) saveQueue(ok string) {
	m.save("review queue", func() error { return errors.Join(m.queue.Save(), m.front.Save()) }, ok)
}

// queuePos is the PR's 1-based place in the review queue, or 0 when it is not queued.
func (m model) queuePos(key string) int {
	for i, k := range m.queue {
		if k == key {
			return i + 1
		}
	}
	return 0
}

func (m model) activate() (model, tea.Cmd) {
	it := m.selectedItem()
	if it == nil {
		return m, nil
	}
	if it.header {
		k := m.collapseKey(it.repo)
		m.collapsed[k] = !m.collapsed[k]
		return m, nil
	}
	w, _ := it.work()
	if _, live := m.byName[w.agent]; live {
		if err := m.be.Focus(w.agent); err != nil {
			m.setStatus(err.Error(), true)
		} else {
			m.setStatus("jumped to "+w.agent, false)
		}
		return m, nil
	}
	if m.inflight[w.key] {
		m.setStatus(w.agent+" is already starting", false)
		return m, nil
	}
	if it.task == nil && m.onlySavedPRs() || it.task != nil && m.savedTasks[it.task.Source] {
		m.setStatus(w.label+" is from the saved copy: wait for the refresh before starting an agent", false)
		return m, nil
	}
	var cmd tea.Cmd
	switch {
	case it.task != nil:
		return m.startTask(*it.task) // starts at once with a mapped repo, else asks
	case it.issue != nil:
		prompt, err := m.prompts.IssueStart(*it.issue, m.workDir(w.repo))
		cmd = m.startWorkCmd(w, prompt, err, "started "+w.agent)
	default:
		p := *it.pr
		if !p.Status.Actionable() {
			m.setStatus(fmt.Sprintf("#%d is %s: nothing for an agent to do", p.Number, p.Status.Label()), false)
			return m, nil
		}
		if !p.Mine && !m.cfg.Demo {
			if _, err := m.repoDir(w.repo, w.repoName); err != nil {
				if m.confirmClone != w.key {
					m.confirmClone = w.key
					m.setStatus("No clone of "+w.repo+". Press enter again to start a clone agent in "+m.cloneRoot().Path+", then start the reviewer after verification.", false)
					return m, nil
				}
				m.cloneApproved, m.confirmClone = w.key, ""
			}
		}
		cmd = m.startCmd(p, "started "+w.agent)
		m.cloneApproved = ""
	}
	if it.pr != nil && !it.pr.Mine && m.queuePos(w.key) > 0 {
		m.manualQueue[w.key] = true
	}
	m.inflight[w.key] = true
	if m.confirmClone == "" && it.pr != nil && !it.pr.Mine {
		if _, err := m.repoDir(w.repo, w.repoName); err != nil {
			m.setStatus("Cloning "+w.repo+" before starting reviewer…", false)
			return m, cmd
		}
	}
	m.setStatus("starting "+w.agent+"…", false)
	return m, cmd
}

func (m model) toggleWatch() model {
	p := m.selectedPR()
	if p == nil {
		if it := m.selectedItem(); it != nil && (it.issue != nil || it.task != nil) {
			m.setStatus("watchers follow PRs; issues and tasks have none", false)
		}
		return m
	}
	if _, ok := m.watches[p.Key()]; ok {
		delete(m.watches, p.Key())
		m.setStatus(fmt.Sprintf("stopped watching #%d", p.Number), false)
	} else if m.onlySavedPRs() {
		// A baseline from old data would count what happened since as new activity.
		m.setStatus(fmt.Sprintf("#%d is from the saved copy: wait for the refresh before watching it", p.Number), false)
		return m
	} else {
		// Baseline is the current state: only activity from now on triggers the agent.
		m.watches[p.Key()] = agents.Baseline(*p)
		what := "new review feedback"
		if !p.Mine {
			what = "a re-request"
		}
		m.setStatus(fmt.Sprintf("watching #%d for %s", p.Number, what), false)
	}
	m.save("watches", m.watches.Save, m.status)
	return m
}

// save writes a state file (not in demo mode) and reports the error, or ok when non-empty.
func (m *model) save(what string, write func() error, ok string) {
	var err error
	if !m.cfg.Demo {
		err = write()
	}
	switch {
	case err != nil:
		m.setStatus("saving "+what+": "+err.Error(), true)
	case ok != "":
		m.setStatus(ok, false)
	}
}

// ---- update ----

// Update applies msg, then keeps the cursor in range and the scroll offset following it.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	was := m.selectedItem()
	next, cmd := m.update(msg)
	switch msg.(type) {
	case agentRestMsg: // it selects the agent's row
	case prsMsg, tasksMsg: // new data can move rows: stay on the one selected
		next.selectAgain(was)
	default:
		// An agent starting or settling moves its PR's group and stack to the top, so stay
		// on the selected row unless this message moved the cursor or reshaped the list.
		if next.cursor == m.cursor && next.tab == m.tab && next.filter == m.filter && next.grouped == m.grouped && next.byUser == m.byUser {
			next.selectAgain(was)
		}
	}
	n := len(next.items())
	next.cursor = max(min(next.cursor, n-1), 0)
	next.offset = next.scroll()
	readyCmd := next.syncReadiness()
	if !next.wide() {
		next.agentSel = "" // the Agents panel is not on the screen
	}
	if next.agentSel != "" && next.agentSel != m.agentSel {
		cmd = tea.Batch(cmd, followLater(next.agentSel))
	}
	if w, _ := next.selectedWork(); next.agentSel == "" && w.agent != "" {
		if old, _ := m.selectedWork(); old.agent != w.agent {
			next.showAgent(w.agent)
		}
	}
	if next.width > 0 && next.height > 0 {
		detail := next.panels().detail
		h := detail.h - 2
		_, lines := next.panelDetail(detail.w - 2)
		next.detailOffset = min(max(next.detailOffset, 0), max(len(lines)-max(h, 1), 0))
	}
	if readyCmd != nil {
		cmd = tea.Batch(cmd, readyCmd)
	}
	return next, cmd
}

func (m model) update(msg tea.Msg) (model, tea.Cmd) {
	switch msg := msg.(type) {
	case agentRestMsg:
		if msg.id == m.agentSel && m.followAgent() {
			return m, m.tailCmd()
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case readinessMsg:
		if msg.token == m.readinessToken {
			m.readinessLoading = false
			m.readinessCancel = nil
			if msg.err != nil {
				m.readinessError = msg.err.Error() // details already shown stay, marked as old
			} else {
				m.readiness = &msg.data
				m.readinessError = ""
				if !msg.data.Incomplete() {
					m.details[m.readinessFocus] = m.readiness
					return m, m.saveDetails()
				}
			}
		}
	case approvalMsg:
		delete(m.approvalPending, msg.key)
		if msg.err != nil {
			m.setStatus("Approval was not confirmed. Check GitHub before retrying: "+msg.err.Error(), true)
			return m, nil
		}
		focused := false
		if p := m.selectedPR(); p != nil && p.Key() == msg.key {
			focused = true
		}
		matched := false
		for i := range m.review {
			p := &m.review[i]
			if p.Key() == msg.key && p.HeadOID == msg.sha {
				p.Status = github.StatusReviewed
				if m.cfg.Demo {
					m.applyDemoApproval(p)
				}
				matched = true
			}
		}
		if m.cfg.Demo {
			if m.demoApprovals == nil {
				m.demoApprovals = map[string]string{}
			}
			m.demoApprovals[msg.key] = msg.sha
		}
		if matched {
			if pos := m.queuePos(msg.key); pos > 0 {
				m.queue = append(m.queue[:pos-1:pos-1], m.queue[pos:]...)
				delete(m.front, msg.key)
				m.saveQueue("")
			}
			if focused {
				for i, it := range m.items() {
					if it.pr != nil && it.pr.Key() == msg.key {
						m.cursor = i
						break
					}
				}
			}
		}
		note := "Approval submitted for " + msg.key + " at " + msg.sha + "; refresh confirms current status"
		if m.cfg.Demo {
			note = "Demo approval simulated for " + msg.key
		}
		m.approvalNotice, m.approvalNoticeKey, m.approvalNoticeUntil = note, msg.key, time.Now().Add(8*time.Second)
		m.setStatus(note, false)
		m.addEvents(Event{At: time.Now(), Kind: EventGood, Text: note, Key: msg.key})
		m.readinessToken = ""
		if !m.loading {
			m.loading = true
			return m, m.fetchPRs()
		}
		return m, nil

	case rateMsg:
		m.rate = msg.rate
		m.setStatus(fmt.Sprintf("GitHub rate limit reached: polling resumes at %s", m.rate.ResetAt.Local().Format("15:04")), true)

	case tasksMsg:
		return m.gotTasks(msg), nil
	case taskTickMsg:
		return m, tea.Batch(m.fetchTasks(), m.tick(msg))

	case prsMsg:
		m.loading = false
		if msg.err != nil {
			m.githubErr = msg.err.Error()
			m.setStatus(msg.err.Error(), true)
			if strings.Contains(strings.ToLower(msg.err.Error()), "rate limit") {
				// Learn the reset time over REST so polling waits instead of failing each minute.
				return m, func() tea.Msg {
					r, err := github.FetchRateLimit()
					if err != nil {
						return nil
					}
					return rateMsg{r}
				}
			}
			return m, nil
		}
		if m.cfg.Demo {
			m.applyDemoApprovals(&msg.snap)
		}
		if m.statusErr && m.status == m.githubErr {
			m.setStatus("GitHub reconnected", false)
		}
		m.githubErr = ""
		m.rate = msg.snap.Rate
		var cmds []tea.Cmd
		if !m.refreshed.IsZero() {
			prev := map[string]github.PR{}
			for _, p := range m.allPRs() {
				prev[p.Key()] = p
			}
			m.login, m.mine, m.review, m.issues = msg.snap.Login, msg.snap.Mine, msg.snap.Review, msg.snap.Issues
			next := map[string]github.PR{}
			for _, p := range m.allPRs() {
				next[p.Key()] = p
			}
			m.addEvents(PREvents(prev, next, time.Now())...)
		} else {
			m.login, m.mine, m.review, m.issues = msg.snap.Login, msg.snap.Mine, msg.snap.Review, msg.snap.Issues
		}
		m.refreshed = time.Now()
		m.flowerPulseUntil = time.Now().Add(2 * time.Second)
		m.pruneModes()
		m.pruneDetails()
		m.autoQueue()
		if m.orderQueue() { // reviews.priority may have changed since the queue was saved
			m.saveQueue("")
		}
		// The list refreshes every minute; watchers act at most every watchGap, so
		// agents are woken once per batch of feedback instead of per comment.
		if m.agents != nil && time.Since(m.watchedAt) >= m.cfg.WatchGap {
			m.watchedAt = time.Now()
			cmds = append(cmds, m.runWatchers()...)
		}
		return m, tea.Batch(cmds...)

	case agentsMsg:
		m.agentBusy = false
		if msg.err != nil {
			m.setStatus(msg.err.Error(), true)
			return m, nil
		}
		var cmds []tea.Cmd
		if m.agents != nil {
			evs, blocked := AgentEvents(m.agents, msg.agents, time.Now())
			m.addEvents(evs...)
			for _, a := range blocked {
				cmds = append(cmds, m.notifyCmd("cutie: agent needs you", a.Label()))
			}
		}
		at, _, highlighted := m.selectedAgent()
		m.agents = msg.agents
		if _, _, still := m.selectedAgent(); highlighted && !still {
			m.selectAgent(at) // its pane closed: the next row takes its place
		}
		m.byName = map[string]herdr.Agent{}
		for _, a := range msg.agents {
			if a.Name != "" {
				m.byName[a.Name] = a
			}
		}
		for name, at := range m.started {
			if _, listed := m.byName[name]; listed || time.Since(at) >= startGrace {
				delete(m.started, name)
			}
		}
		if m.tailFor != "" {
			if _, live := m.byName[m.tailFor]; !live {
				m.tail, m.tailFor = nil, ""
			}
		}
		m.dropStarted()
		cmds = append(cmds, m.tellCopilot()...)
		cmds = append(cmds, m.runQueue()) // before the return, which copies m
		return m, tea.Batch(append(cmds, m.tailCmd())...)

	case tailMsg:
		m.tail, m.tailFor = msg.lines, msg.name

	case limitsMsg:
		if msg.err != nil {
			m.setStatus(msg.err.Error(), true)
			return m, nil
		}
		m.limits = msg.limits
		if l, ok := m.fiveHour(); ok {
			was := m.paused
			m.paused = l.Used >= m.cfg.Guard
			switch {
			case m.paused && !was:
				m.addEvents(Event{At: time.Now(), Kind: EventBad, Text: fmt.Sprintf("watchers paused: 5h window at %.0f%%", l.Used*100)})
			case was && !m.paused:
				m.addEvents(Event{At: time.Now(), Kind: EventGood, Text: "watchers resumed"})
			}
		}
		return m, nil

	case statsMsg:
		if msg.err != nil {
			m.setStatus(msg.err.Error(), true)
			return m, nil
		}
		m.stats = &msg.stats

	case gptMsg:
		m.gptLoaded, m.gptErr = true, ""
		if msg.err != nil {
			m.gptErr = msg.err.Error() // the last good answer stays, marked as old
		} else {
			m.gpt = msg.accounts
		}
	case systemMsg:
		if msg.err != nil {
			if !m.sysErr { // polled every few seconds: report a failure once, not each time
				m.setStatus("system stats: "+msg.err.Error(), true)
			}
			m.sys, m.sysErr = nil, true
			return m, nil
		}
		m.sys, m.sysErr = &msg.stats, false

	case ghTickMsg:
		if m.loading {
			return m, m.tick(msg) // previous poll still running
		}
		if m.rateLow() {
			m.setStatus(fmt.Sprintf("GitHub budget low (%d left): polling resumes at %s", m.rate.Remaining, m.rate.ResetAt.Local().Format("15:04")), true)
			return m, m.tick(msg)
		}
		m.loading = true
		return m, tea.Batch(m.fetchPRs(), m.tick(msg))
	case agentTickMsg:
		if m.agentBusy {
			return m, m.tick(msg)
		}
		m.agentBusy = true
		return m, tea.Batch(m.fetchAgents(), m.tick(msg))
	case limitTickMsg:
		return m, tea.Batch(m.fetchLimits(), m.fetchGPT(), m.tick(msg))
	case statsTickMsg:
		return m, tea.Batch(m.fetchStats(), m.tick(msg))
	case systemTickMsg:
		return m, tea.Batch(m.fetchSystem(), m.tick(msg))
	case flowerTickMsg:
		m.logoFrame = (m.logoFrame + 1) % 20
		m.flowerFrame = (m.logoFrame/4)%2 == 1
		return m, m.tick(msg)
	case releaseTickMsg:
		return m, tea.Batch(m.fetchRelease(), m.tick(msg))
	case releaseMsg:
		if msg.tag != m.latest && newerRelease(m.cfg.Version, msg.tag) {
			m.latest = msg.tag
			m.addEvents(Event{At: time.Now(), Kind: EventGood, Text: fmt.Sprintf("upstream cutie %s is out (this build %s): merge it into the fork: %s; %s %s", msg.tag, m.cfg.Version, mergeHint, addUpstreamWhen, addUpstream)})
		}

	case dispatchMsg:
		delete(m.inflight, msg.key)
		if msg.copilot && msg.err != nil {
			// Nothing reached the agent: its saved autopilot stays, so the next agent list
			// tells it again, and the queue has nothing new to settle.
			m.setStatus(msg.err.Error(), true)
			m.addEvents(Event{At: time.Now(), Kind: EventBad, Text: msg.err.Error(), Key: msg.key})
			return m, nil
		}
		if m.manualQueue[msg.key] { // started from its row while queued
			delete(m.manualQueue, msg.key)
			if msg.err == nil {
				if pos := m.queuePos(msg.key); pos > 0 {
					m.queue = append(m.queue[:pos-1:pos-1], m.queue[pos:]...)
					delete(m.front, msg.key)
					m.saveQueue("")
				}
				m.queueMissing = ""
			}
		}
		m.queueAfter = time.Now().Add(queueSettle)
		if msg.err != nil {
			m.setStatus(msg.err.Error(), true)
			return m, nil
		}
		if msg.copilot {
			delete(m.modes, msg.key)
			m.save("review modes", m.modes.Save, "")
		}
		if _, listed := m.byName[msg.started]; msg.started != "" && !listed {
			m.started[msg.started] = time.Now()
		}
		m.setStatus(msg.note, false)
		m.addEvents(Event{At: time.Now(), Kind: EventInfo, Text: msg.note, Key: msg.key})
		return m, nil

	case tea.MouseMsg:
		if m.mode != inputNone {
			return m, nil
		}
		if m.approvePrompt != nil {
			switch {
			case msg.Button == tea.MouseButtonWheelUp:
				m.detailOffset = max(0, m.detailOffset-1)
			case msg.Button == tea.MouseButtonWheelDown:
				m.detailOffset++
			case msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress:
				if k, ok := m.footerKeyAt(msg.X, msg.Y); ok {
					return m.updateKey(keyMessage(k))
				}
				if k, ok := m.approvalModalAt(msg.X, msg.Y); ok {
					return m.updateKey(keyMessage(k))
				}
			}
			return m, nil
		}
		if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && m.approvalAt(msg.X, msg.Y) {
			return m.requestApproval()
		}
		if m.history && msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && m.detailContains(msg.X, msg.Y) {
			i := m.detailLine(msg.Y)
			m.historyCursor = i
			m.openEvent(i)
			return m, m.tailCmd()
		}
		if m.linkMode && msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && m.detailContains(msg.X, msg.Y) {
			i := m.detailLine(msg.Y)
			if it := m.selectedItem(); it != nil && it.issue != nil && i >= 0 && i < len(it.issue.Linked) {
				m.openLinked(it.issue.Linked[i])
			}
			return m, m.tailCmd()
		}
		if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress {
			if k, ok := m.actionAt(msg.X, msg.Y); ok {
				return m.updateKey(keyMessage(k))
			}
		}
		switch {
		case m.drag != borderNone && msg.Action == tea.MouseActionMotion:
			m.dragTo(msg.X, msg.Y)
		case m.drag != borderNone && msg.Action == tea.MouseActionRelease:
			m.dragTo(msg.X, msg.Y)
			m.drag = borderNone
			m.save("sizes", m.sizes.Save, "layout saved · = resets it")
		case msg.Button == tea.MouseButtonWheelUp:
			if m.detailContains(msg.X, msg.Y) {
				m.detailOffset = max(0, m.detailOffset-1)
			} else if m.panels().agents.contains(msg.X, msg.Y) {
				m.scrollAgents(-1, msg.X, msg.Y)
			} else {
				m.cursor--
			}
		case msg.Button == tea.MouseButtonWheelDown:
			if m.detailContains(msg.X, msg.Y) {
				m.detailOffset++
			} else if m.panels().agents.contains(msg.X, msg.Y) {
				m.scrollAgents(1, msg.X, msg.Y)
			} else {
				m.cursor++
			}
		case msg.Action == tea.MouseActionMotion:
			m.agentSel = m.hovered(msg.X, msg.Y)
		case msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress:
			if k, ok := m.footerKeyAt(msg.X, msg.Y); ok {
				return m.updateKey(keyMessage(k))
			}
			if msg.Y == headerH+m.mainH() && (m.confirmClone != "" || m.pendingURL != "") {
				m.confirmClone, m.pendingURL = "", ""
				m.setStatus("Cancelled", false)
				return m, nil
			}
			m.pendingURL = ""
			if row, ok := m.itemAt(msg.X, msg.Y); !ok || row != m.cursor {
				m.confirmClone = ""
			}
			if msg.Y == headerH+m.mainH() && m.connectionWarning() != "" {
				return m.updateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
			}
			if msg.Y == headerH+m.mainH() && len(m.queue) > 0 && m.queueMissing == m.queue[0] {
				if !m.revealWork(m.queueMissing) {
					m.setStatus("Queued review is no longer available", true)
				}
				return m, m.tailCmd()
			}
			if msg.Y == headerH+m.mainH() && !m.statusErr && time.Now().Before(m.approvalNoticeUntil) {
				if !m.revealWork(m.approvalNoticeKey) {
					m.setStatus("Approved PR is no longer in the list", true)
				}
				return m, m.tailCmd()
			}
			if msg.Y == headerH+m.mainH() && !m.statusErr && time.Since(m.statusAt) < 6*time.Second && len(m.events) > 0 && m.status == m.events[0].Text {
				m.openEvent(0)
				return m, m.tailCmd()
			}
			if lp, ok := m.linkedAt(msg.X, msg.Y); ok {
				m.confirmClone = ""
				m.openLinked(lp)
				return m, m.tailCmd()
			}
			if b := m.borderAt(msg.X, msg.Y); b != borderNone {
				m.drag = b
				m.setStatus("resizing: drag, then release", false)
				return m, nil
			}
			if tab, ok := m.tabAt(msg.X, msg.Y); ok {
				m.tab, m.cursor, m.offset, m.detailOffset = tab, 0, 0, 0
				m.linkMode, m.history, m.actions, m.usageView = false, false, false, false
				return m, m.tailCmd()
			}
			if m.covered() {
				return m, nil
			}
			if row, ok := m.itemAt(msg.X, msg.Y); ok {
				if m.items()[row].header {
					m.cursor = row
					return m.activate()
				}
				if row == m.cursor {
					return m.activate() // click a selected row = Enter
				}
				m.cursor = row
				m.detailOffset = 0
				return m, m.tailCmd()
			}
			if key, ok := m.queueAt(msg.X, msg.Y); ok {
				if !m.revealWork(key) {
					m.setStatus("Queued review is no longer available", true)
				}
				return m, m.tailCmd()
			}
			if a, ok := m.agentAt(msg.X, msg.Y); ok {
				if agentID(a) == m.agentSel {
					return m.jumpTo(a), nil // click a highlighted row = Enter
				}
				m.agentSel = agentID(a) // the terminal sent no hover, or the rows moved
				return m, nil
			}
		}

	case tea.KeyMsg:
		if m.mode != inputNone {
			return m.updateInput(msg)
		}
		return m.updateKey(msg)
	}
	return m, nil
}

func (m model) updateInput(msg tea.KeyMsg) (model, tea.Cmd) {
	if m.mode == inputRepo {
		return m.updatePicker(msg)
	}
	switch msg.String() {
	case "esc":
		if m.mode == inputFilter {
			m.filter = ""
		}
		m.mode = inputNone
		m.input.Blur()
		return m, nil
	case "enter":
		mode, text := m.mode, strings.TrimSpace(m.input.Value())
		m.mode = inputNone
		m.input.Blur()
		if mode == inputPrompt && text != "" {
			w, ok := m.selectedWork()
			if !ok {
				return m, nil
			}
			m.setStatus("sending to "+w.agent+"…", false)
			return m, m.promptCmd(w.key, w.agent, text, "sent to "+w.agent)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.mode == inputFilter {
		m.filter = m.input.Value()
		m.cursor = 0
	}
	return m, cmd
}

// closeAgent closes the pane of the selected row's agent, after a second `x`.
func (m model) closeAgent() (model, tea.Cmd) {
	w, ok := m.selectedWork()
	if !ok {
		return m, nil
	}
	a, live := m.byName[w.agent]
	if !live {
		m.confirmClose = herdr.Agent{}
		m.setStatus(w.label+" has no agent pane to close", true)
		return m, nil
	}
	return m.closePane(w.key, a)
}

func (m model) updateKey(msg tea.KeyMsg) (model, tea.Cmd) {
	if m.approvePrompt != nil {
		switch msg.String() {
		case "V":
			return m.confirmApproval()
		case "q", "ctrl+c":
			m.approvePrompt = nil
			return m, tea.Quit
		default:
			m.approvePrompt = nil
			m.detailOffset = 0
			m.setStatus("Approval cancelled", false)
			return m, nil
		}
	}
	if msg.String() != "o" {
		m.pendingURL = ""
	}
	if m.linkMode {
		it := m.selectedItem()
		if it == nil || it.issue == nil {
			m.linkMode = false
			return m, nil
		}
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "esc", "L":
			m.linkMode = false
			m.detailOffset = 0
		case "up", "k":
			m.linkCursor = max(0, m.linkCursor-1)
		case "down", "j":
			m.linkCursor = min(len(it.issue.Linked)-1, m.linkCursor+1)
		case "enter":
			if m.linkCursor >= 0 && m.linkCursor < len(it.issue.Linked) {
				m.openLinked(it.issue.Linked[m.linkCursor])
			}
		case "o":
			if m.pendingURL != "" {
				if err := m.be.Open(m.pendingURL); err != nil {
					m.setStatus(err.Error(), true)
				}
				m.pendingURL = ""
			}
		}
		if !m.linkMode {
			return m, m.tailCmd()
		}
		height := m.panels().detail.h - 2
		if m.linkCursor < m.detailOffset {
			m.detailOffset = m.linkCursor
		}
		if m.linkCursor >= m.detailOffset+height {
			m.detailOffset = m.linkCursor - height + 1
		}
		return m, nil
	}
	if m.history {
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "esc", "H":
			m.history = false
			m.detailOffset = 0
		case "up", "k":
			m.historyCursor = max(0, m.historyCursor-1)
		case "down", "j":
			m.historyCursor = min(max(len(m.events)-1, 0), m.historyCursor+1)
		case "enter":
			m.openEvent(m.historyCursor)
		}
		if !m.history {
			return m, m.tailCmd()
		}
		height := m.panels().detail.h - 2
		if m.historyCursor < m.detailOffset {
			m.detailOffset = m.historyCursor
		}
		if m.historyCursor >= m.detailOffset+height {
			m.detailOffset = m.historyCursor - height + 1
		}
		return m, nil
	}
	if msg.String() != "enter" {
		m.confirmClone = ""
	}
	if msg.String() != "x" && agentID(m.confirmClose) != "" {
		m.setStatus("kept "+m.confirmClose.Label()+"'s pane", false) // any other key cancels a pending close
		m.confirmClose = herdr.Agent{}
	}
	next, cmd, ok := m.agentKey(msg.String())
	if ok {
		return next, cmd
	}
	m = next
	moved := true
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "x":
		return m.closeAgent()
	case "up", "k":
		m.cursor--
	case "down", "j":
		m.cursor++
	case "pgup":
		m.cursor -= m.listHeight()
	case "pgdown":
		m.cursor += m.listHeight()
	case "home":
		m.cursor = 0
	case "end":
		m.cursor = len(m.items()) - 1
	case "tab":
		m.tab, m.cursor = m.nextTab(true), 0
	case "shift+tab":
		m.tab, m.cursor = m.nextTab(false), 0
	case "1", "2", "3", "4", "5": // the nth tab shown
		tabs := m.tabs()
		n := int(msg.String()[0] - '1')
		if n >= len(tabs) {
			return m, nil
		}
		m.tab, m.cursor = tabs[n], 0
	default:
		moved = false
	}
	if moved {
		m.detailOffset = 0
		m.cursor = max(min(m.cursor, len(m.items())-1), 0)
		return m, m.tailCmd() // refresh the preview for the new selection
	}

	switch msg.String() {
	case "V":
		return m.requestApproval()
	case "enter":
		return m.activate()
	case "H":
		m.history, m.actions, m.help, m.usageView, m.detailOffset, m.historyCursor = true, false, false, false, 0, 0
	case "A":
		m.actions, m.history, m.help, m.usageView, m.detailOffset = !m.actions, false, false, false, 0
	case "L":
		if it := m.selectedItem(); it != nil && it.issue != nil && len(it.issue.Linked) > 0 {
			m.linkMode, m.linkCursor, m.detailOffset, m.history, m.actions, m.usageView = true, 0, 0, false, false, false
		}
	case "U":
		m.usageView, m.history, m.actions, m.help, m.linkMode, m.detailOffset = !m.usageView, false, false, false, false, 0
	case "D":
		m.narrowDetail = !m.narrowDetail
		m.detailOffset = 0
	case "[":
		m.detailOffset = max(0, m.detailOffset-1)
	case "]":
		m.detailOffset++
	case "<", ">":
		m = m.moveQueued(msg.String() == "<")
	case " ":
		if it := m.selectedItem(); it != nil {
			k := m.collapseKey(it.repo)
			m.collapsed[k] = !m.collapsed[k]
			if !it.header { // keep the cursor on the group being folded
				for i, x := range m.items() {
					if x.header && x.repo == it.repo {
						m.cursor = i
					}
				}
			}
		}
	case "w":
		m = m.toggleWatch()
	case "m":
		return m.toggleMode()
	case "a":
		m = m.toggleQueue()
	case "o":
		if m.pendingURL != "" {
			if err := m.be.Open(m.pendingURL); err != nil {
				m.setStatus(err.Error(), true)
			}
			m.pendingURL = ""
			return m, nil
		}
		if w, ok := m.selectedWork(); ok {
			if err := m.be.Open(w.url); err != nil {
				m.setStatus(err.Error(), true)
			}
		}
	case "s":
		m.sort = (m.sort + 1) % 3
		m.setStatus("sort: "+m.sort.String(), false)
	case "g":
		m.grouped = !m.grouped
		m.cursor = 0
	case "u":
		m.byUser = !m.byUser
		m.grouped = true
		m.cursor = 0
	case "b":
		m.hideBots = !m.hideBots
		m.cursor = 0
	case "d":
		m.hideDrafts = !m.hideDrafts
		m.cursor = 0
	case "/":
		m.mode = inputFilter
		m.input.SetValue(m.filter)
		m.input.CursorEnd()
		return m, m.input.Focus()
	case "p":
		w, ok := m.selectedWork()
		if !ok {
			return m, nil
		}
		if _, live := m.byName[w.agent]; !live {
			m.setStatus(w.label+" has no agent to prompt", true)
			return m, nil
		}
		m.mode = inputPrompt
		m.input.SetValue("")
		return m, m.input.Focus()
	case "=":
		m.sizes = state.DefaultSizes()
		m.save("sizes", m.sizes.Save, "layout reset")
	case "?":
		m.help = !m.help
		m.usageView, m.actions, m.history, m.linkMode, m.detailOffset = false, false, false, false, 0
	case "esc":
		m.help = false
		m.actions, m.history, m.narrowDetail, m.usageView, m.detailOffset = false, false, false, false, 0
		if m.filter != "" {
			m.filter = ""
			m.cursor = 0
		}
	case "R":
		// Force: refresh everything and run the watchers on the result, without waiting
		// for the watcher interval. The spending guard still applies.
		m.watchedAt = time.Time{}
		m.setStatus("force refresh: watchers run when GitHub answers", false)
		if m.loading {
			return m, m.fetchTasks() // the fetch in flight will run them
		}
		m.loading = true
		return m, tea.Batch(m.fetchPRs(), m.fetchLimits(), m.fetchStats(), m.fetchTasks())
	case "r":
		if !m.loading {
			m.loading = true
			return m, tea.Batch(m.fetchPRs(), m.fetchLimits(), m.fetchStats(), m.fetchTasks())
		}
		return m, m.fetchTasks()
	}
	return m, nil
}

// newProgram is tea.NewProgram; tests swap in one that reads keys from a string.
var newProgram = tea.NewProgram

// Run shows the dashboard until the user quits.
func Run(cfg config.Config, ps agents.Prompts, w state.Watches, q state.Queue, f state.QueueFront, md state.Modes, s state.Sizes, seen state.SeenReviews) error {
	_, err := newProgram(newModel(cfg, ps, w, q, f, md, s, seen), tea.WithAltScreen(), tea.WithMouseAllMotion(), tea.WithFilter(dropIdleMotion)).Run()
	return err
}
