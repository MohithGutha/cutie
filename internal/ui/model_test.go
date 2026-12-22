package ui

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/omp"
	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/system"
	"github.com/rohansharmasitoula/cutie/internal/testutil"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
	"github.com/rohansharmasitoula/cutie/internal/usage"
)

// fakeBackend serves set data and records what the dashboard asks the outside world
// to do. Each *Err field makes that call fail.
type fakeBackend struct {
	snap   github.Snapshot
	agents []herdr.Agent
	limits []omp.Limit
	stats  usage.Stats
	tail   []string

	tailErr, focusErr, openErr, closeErr, promptErr error
	latest                                          string // the newest release tag
	latestErr                                       error

	starts   []startCall
	prompts  []string // agent names prompted
	texts    []string // what each prompt said
	notified []string // titles
	focused  []string
	opened   []string
	closed   []string // pane ids
}

type startCall struct {
	ws, tab, dir, agent, kind, prompt string
	args                              []string
}

func (f *fakeBackend) Snapshot() (github.Snapshot, error) { return f.snap, nil }
func (f *fakeBackend) Agents() ([]herdr.Agent, error)     { return f.agents, nil }
func (f *fakeBackend) Limits() ([]omp.Limit, error)       { return f.limits, nil }
func (f *fakeBackend) Stats() (usage.Stats, error)        { return f.stats, nil }
func (f *fakeBackend) Saved() savedData                   { return savedData{} }
func (f *fakeBackend) GPT() ([]omp.Account, error)        { return nil, nil }

// Readiness answers at once with an error, so tests never reach GitHub and never save
// PR details (only a complete answer is saved).
func (f *fakeBackend) Readiness(context.Context, string, int) (github.Readiness, error) {
	return github.Readiness{}, errors.New("no GitHub in tests")
}
func (f *fakeBackend) System() (system.Stats, error) { return system.Stats{}, nil }
func (f *fakeBackend) Tasks(tracker.Source) ([]tracker.Task, error) {
	return nil, nil
}
func (f *fakeBackend) Tail(string, int) ([]string, error) { return f.tail, f.tailErr }
func (f *fakeBackend) Start(ws, tab, dir, agent, kind, prompt string, args []string) error {
	f.starts = append(f.starts, startCall{ws, tab, dir, agent, kind, prompt, args})
	return nil
}
func (f *fakeBackend) Prompt(agent, text string) error {
	f.prompts, f.texts = append(f.prompts, agent), append(f.texts, text)
	return f.promptErr
}
func (f *fakeBackend) Notify(title, _ string) error {
	f.notified = append(f.notified, title)
	return nil
}
func (f *fakeBackend) Focus(agent string) error {
	f.focused = append(f.focused, agent)
	return f.focusErr
}
func (f *fakeBackend) LatestRelease() (string, error) { return f.latest, f.latestErr }
func (f *fakeBackend) Open(url string) error          { f.opened = append(f.opened, url); return f.openErr }
func (f *fakeBackend) Close(pane string) error        { f.closed = append(f.closed, pane); return f.closeErr }

func newTestModel(t *testing.T, cfg config.Config) (model, *fakeBackend) {
	t.Helper()
	testutil.Isolate(t)
	ps, err := agents.LoadPrompts(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg.Issues = true // config.Load's default: the GitHub issues tab is on
	m := newModel(cfg, ps, state.Watches{}, nil, state.QueueFront{}, state.Modes{}, state.DefaultSizes(), state.SeenReviews{})
	fb := &fakeBackend{}
	m.be = fb
	return m, fb
}

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	d := filepath.Join(parts...)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestCloneForUsesTheFolders(t *testing.T) {
	root := t.TempDir()
	direct := gitClone(t, root, "api")
	nested := gitClone(t, root, "acme", "web")
	m, _ := newTestModel(t, config.Config{Folders: folders(root)})

	if d, f, err := m.cloneFor("acme/api"); err != nil || d != direct || f.Path != root {
		t.Fatalf("direct: %q %+v %v", d, f, err)
	}
	if d, _, err := m.cloneFor("acme/web"); err != nil || d != nested {
		t.Fatalf("one level down: %q %v", d, err)
	}
	if _, _, err := m.cloneFor("acme/nope"); err == nil || !strings.Contains(err.Error(), "no clone of acme/nope in "+root) {
		t.Fatalf("missing clone: %v", err)
	}
	// The clone at api belongs to acme/api, so someone else's api is not opened there
	// (clones.Find has the rules).
	if _, _, err := m.cloneFor("someone-else/api"); err == nil {
		t.Fatal("a clone of a different owner's repo must not be used")
	}
	m.cfg.Demo = true
	if d, f, err := m.cloneFor("acme/nope"); d != "" || f.Path != "" || err != nil {
		t.Fatalf("demo: %q %v", d, err)
	}
}

// The dashboard starts from the saved review queue, front marks, review modes and listed
// review requests, so they survive a restart and the next save keeps them. The demo
// shows none of yours.
func TestNewModelKeepsTheSavedQueueAndModes(t *testing.T) {
	testutil.Isolate(t)
	q, front, md := state.Queue{"acme/api#5", "acme/api#6"}, state.QueueFront{"acme/api#6": true}, state.Modes{"acme/api#5": "autopilot"}
	seen := state.SeenReviews{Login: "me", Reviews: map[string]state.Seen{"acme/api#5": {}}}
	m := newModel(config.Config{}, agents.Prompts{}, state.Watches{}, q, front, md, state.DefaultSizes(), seen)
	if !slices.Equal(m.queue, q) || !maps.Equal(m.front, front) || !maps.Equal(m.modes, md) || !reflect.DeepEqual(m.seen, seen) {
		t.Fatalf("queue %v front %v modes %v seen %v", m.queue, m.front, m.modes, m.seen)
	}
	m = newModel(config.Config{Demo: true}, agents.Prompts{}, state.Watches{}, q, front, md, state.DefaultSizes(), seen)
	if len(m.queue) != 0 || len(m.modes) != 0 || m.seen.Reviews != nil {
		t.Fatalf("demo: queue %v modes %v seen %v", m.queue, m.modes, m.seen)
	}
}

var t0 = time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

// minePR is one of your PRs with feedback newer than its last push.
func minePR(repo string, n int) github.PR {
	return github.PR{Repo: "acme/" + repo, RepoName: repo, Number: n, URL: fmt.Sprintf("https://github.com/acme/%s/pull/%d", repo, n),
		Mine: true, Status: github.StatusNeedsWork, LastCommit: t0, LastFeedback: t0.Add(time.Hour), Author: "me", Branch: fmt.Sprintf("b%d", n), Base: "main"}
}

func runCmds(t *testing.T, m *model) {
	t.Helper()
	for _, c := range m.runWatchers() {
		if c != nil {
			c()
		}
	}
}

func TestWatcherStartsAnAgentWhenNoneIsLive(t *testing.T) {
	root := t.TempDir()
	dir := gitClone(t, root, "api")
	m, fb := newTestModel(t, config.Config{Folders: folders(root), AgentKind: "claude"})
	p := minePR("api", 7)
	m.mine = []github.PR{p}
	m.watches[p.Key()] = "" // watched before any feedback

	runCmds(t, &m)

	if len(fb.starts) != 1 {
		t.Fatalf("starts = %+v", fb.starts)
	}
	s := fb.starts[0]
	if s.ws != "acme/api" || s.tab != "fix #7" || s.dir != dir || s.agent != "fix-acme_api-7" || s.kind != "claude" || !strings.Contains(s.prompt, p.URL) {
		t.Fatalf("start = %+v", s)
	}
	if len(fb.notified) != 1 || fb.notified[0] != "cutie: new feedback" {
		t.Fatalf("notified = %q", fb.notified)
	}
	if m.watches[p.Key()] != agents.Baseline(p) || !m.inflight[p.Key()] {
		t.Fatalf("baseline %q inflight %v", m.watches[p.Key()], m.inflight[p.Key()])
	}
	saved, err := state.LoadWatches()
	if err != nil || saved[p.Key()] != agents.Baseline(p) {
		t.Fatalf("watches.json = %v err %v", saved, err)
	}
}

func TestWatcherWakesAnIdleAgentAndWaitsForABusyOne(t *testing.T) {
	root := t.TempDir()
	gitClone(t, root, "api")
	m, fb := newTestModel(t, config.Config{Folders: folders(root), AgentKind: "claude"})
	idle, busy, blocked := minePR("api", 1), minePR("api", 2), minePR("api", 3)
	m.mine = []github.PR{idle, busy, blocked}
	for _, p := range m.mine {
		m.watches[p.Key()] = ""
	}
	m.byName = map[string]herdr.Agent{
		"fix-acme_api-1": {Name: "fix-acme_api-1", Status: "idle"},
		"fix-acme_api-2": {Name: "fix-acme_api-2", Status: "working"},
		"fix-acme_api-3": {Name: "fix-acme_api-3", Status: "blocked"},
	}

	runCmds(t, &m)

	if len(fb.starts) != 0 || len(fb.prompts) != 1 || fb.prompts[0] != "fix-acme_api-1" {
		t.Fatalf("starts %+v prompts %q", fb.starts, fb.prompts)
	}
	if m.watches[busy.Key()] != "" || m.watches[blocked.Key()] != "" {
		t.Fatal("a busy agent's watch keeps its baseline, to retry next time")
	}
}

func TestWatcherHoldsWhilePausedOrQuiet(t *testing.T) {
	root := t.TempDir()
	gitClone(t, root, "api")
	m, fb := newTestModel(t, config.Config{Folders: folders(root)})
	p := minePR("api", 1)
	m.mine = []github.PR{p}

	m.watches[p.Key()] = agents.Baseline(p) // nothing new
	runCmds(t, &m)
	m.watches[p.Key()] = ""
	m.paused = true // spending guard
	runCmds(t, &m)
	if len(fb.starts)+len(fb.prompts) != 0 {
		t.Fatalf("starts %+v prompts %q", fb.starts, fb.prompts)
	}
	if m.watches[p.Key()] != "" {
		t.Fatal("a held watch keeps its baseline")
	}
}

func TestWatchOfAClosedPRIsDropped(t *testing.T) {
	m, _ := newTestModel(t, config.Config{Folders: folders(t.TempDir())})
	m.watches["acme/api#99"] = "x"
	runCmds(t, &m)
	if _, ok := m.watches["acme/api#99"]; ok {
		t.Fatal("watch of a PR no longer open should be removed")
	}
}

// Today there is no cap: every triggered watch with no live agent starts one.
func TestWatchersStartAgentsWithoutACap(t *testing.T) {
	root := t.TempDir()
	gitClone(t, root, "api")
	m, fb := newTestModel(t, config.Config{Folders: folders(root)})
	for n := 1; n <= 6; n++ {
		p := minePR("api", n)
		m.mine = append(m.mine, p)
		m.watches[p.Key()] = ""
	}
	runCmds(t, &m)
	if len(fb.starts) != 6 {
		t.Fatalf("starts = %d, want 6", len(fb.starts))
	}
}

func prItems(its []item) []string {
	var out []string
	for _, it := range its {
		if it.header {
			out = append(out, "["+it.label+"]")
			continue
		}
		out = append(out, strings.Repeat("  ", it.depth)+fmt.Sprintf("#%d", it.pr.Number))
	}
	return out
}

func TestItemsGroupByRepoAndNestStacks(t *testing.T) {
	m, _ := newTestModel(t, config.Config{})
	pr := func(repo string, n int, author, branch, base string) github.PR {
		return github.PR{Repo: "acme/" + repo, RepoName: repo, Number: n, Author: author, Branch: branch, Base: base,
			Mine: true, Status: github.StatusInReview, UpdatedAt: t0.Add(-time.Duration(n) * time.Minute)}
	}
	m.mine = []github.PR{
		pr("web", 10, "me", "w1", "main"),
		pr("api", 1, "me", "a1", "main"),
		pr("api", 2, "me", "a2", "a1"),        // stacked on #1
		pr("api", 3, "me", "a3", "a2"),        // stacked on #2
		pr("api", 4, "other", "a4", "a1"),     // different author: not a stack
		pr("api", 5, "me", "staging", "main"), // release PR from a shared branch
		pr("api", 6, "me", "a6", "staging"),   // targets the shared branch: not stacked
	}
	got := strings.Join(prItems(m.items()), " ")
	want := "[api] #1   #2     #3 #4 #5 #6 [web] #10"
	if got != want {
		t.Fatalf("items:\n got  %s\n want %s", got, want)
	}

	m.grouped = false
	if got := strings.Join(prItems(m.items()), " "); strings.Contains(got, "[") {
		t.Fatalf("ungrouped list has headers: %s", got)
	}
}

func TestUrgentSortAndFilters(t *testing.T) {
	m, _ := newTestModel(t, config.Config{})
	mk := func(n int, s github.Status, updated time.Duration) github.PR {
		return github.PR{Repo: "acme/api", RepoName: "api", Number: n, Status: s, Mine: true, UpdatedAt: t0.Add(updated), Title: fmt.Sprintf("title %d", n)}
	}
	bot := mk(9, github.StatusNeedsWork, 0)
	bot.IsBot = true
	draft := mk(8, github.StatusDraft, 0)
	draft.IsDraft = true
	m.mine = []github.PR{mk(1, github.StatusInReview, 0), mk(2, github.StatusNeedsWork, 0), mk(3, github.StatusNeedsWork, time.Hour), bot, draft}

	order := func() string {
		var s []string
		for _, p := range m.visiblePRs() {
			s = append(s, fmt.Sprint(p.Number))
		}
		return strings.Join(s, ",")
	}
	if got := order(); got != "3,2,1,8" {
		t.Fatalf("urgent order (bots hidden by default) = %s", got)
	}
	m.hideDrafts = true
	if got := order(); got != "3,2,1" || m.hiddenCount() != 2 {
		t.Fatalf("drafts hidden: %s, hidden %d", got, m.hiddenCount())
	}
	m.filter = "TITLE 2"
	if got := order(); got != "2" {
		t.Fatalf("filter: %s", got)
	}
}

// folders is one clone folder that opens agents in the clone.
func folders(path string) []config.Folder {
	return []config.Folder{{Path: path, StartIn: config.StartInClone}}
}

// gitClone makes a git clone of acme/<last part> at the joined path and returns it.
func gitClone(t *testing.T, parts ...string) string {
	t.Helper()
	d := mkdir(t, parts...)
	mkdir(t, d, ".git")
	cfg := "[remote \"origin\"]\n\turl = https://github.com/acme/" + filepath.Base(d) + ".git\n"
	if err := os.WriteFile(filepath.Join(d, ".git", "config"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return d
}
