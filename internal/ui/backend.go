package ui

import (
	"context"
	"os/exec"
	"runtime"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/claudecode"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/omp"
	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/system"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
	"github.com/rohansharmasitoula/cutie/internal/usage"
)

// backend is everything the dashboard reads from or does to the outside world.
// The live one talks to gh, herdr, omp and the machine; the demo one serves made-up data.
// Calls run inside tea.Cmd goroutines, one poll of each kind at a time.
type backend interface {
	// Saved is what the last run knew, for the first screen; empty without a cache.
	Saved() savedData
	Snapshot() (github.Snapshot, error)
	Agents() ([]herdr.Agent, error)
	Tail(agent string, lines int) ([]string, error)
	Limits() ([]omp.Limit, error)
	// GPT is each logged-in ChatGPT account's plan windows.
	GPT() ([]omp.Account, error)
	Stats() (usage.Stats, error)
	// System is the machine's CPU and memory use.
	System() (system.Stats, error)
	// Tasks are the open tasks assigned to you in a tracker CUTIE_TRACKERS turns on.
	Tasks(src tracker.Source) ([]tracker.Task, error)
	// Readiness is what the PR detail shows of repo#number: its checks, reviews,
	// threads and whether it can merge.
	Readiness(ctx context.Context, repo string, number int) (github.Readiness, error)

	// Start opens a pane in workspace ws, tab tab (rooted at dir) and starts the agent
	// with args on its command line.
	Start(ws, tab, dir, agent, kind, prompt string, args []string) error
	Prompt(agent, text string) error
	Focus(target string) error // an agent's name or pane ID
	Close(pane string) error
	Notify(title, body string) error
	Open(url string) error
	// LatestRelease is the tag of cutie's newest GitHub release.
	LatestRelease() (string, error)
}

func newBackend(cfg config.Config) backend {
	if cfg.DemoHerdr {
		return newDemoHerdrBackend()
	}
	if cfg.Demo {
		return newDemoBackend()
	}
	roots := make([]string, len(cfg.Folders))
	for i, f := range cfg.Folders {
		roots[i] = f.Path
	}
	b := &liveBackend{roots: roots, spend: cfg.Spend, hasOmp: cfg.HasOmp, gh: github.NewFetcher(prCache(), cfg.SearchScope()), meter: omp.NewCostMeter(), trackers: map[tracker.Source]tracker.Fetcher{}}
	if cfg.Spend == config.SpendClaudeCode {
		var dir string
		if dir, b.claudeErr = claudecode.Dir(); b.claudeErr == nil {
			b.claude = claudecode.NewReader(dir, roots)
		}
	}
	if cfg.ClickUp {
		b.trackers[tracker.ClickUp] = tracker.NewClickUp(cfg.ClickUpToken)
	}
	if cfg.Linear {
		b.trackers[tracker.Linear] = tracker.NewLinear(cfg.LinearKey)
	}
	return b
}

type liveBackend struct {
	roots     []string
	spend     string // the configured usage source
	hasOmp    bool
	claude    *claudecode.Reader // Claude Code's logs, when spend is claude-code
	claudeErr error              // why there is no reader, when spend is claude-code
	gh        *github.Fetcher
	meter     *omp.CostMeter
	trackers  map[tracker.Source]tracker.Fetcher
}

func (b *liveBackend) Tasks(src tracker.Source) ([]tracker.Task, error) {
	ts, err := b.trackers[src].Tasks()
	if err == nil {
		_ = state.SaveCache(taskCache(src), ts) // a miss only costs the next start its head start
	}
	return ts, err
}

func (b *liveBackend) Snapshot() (github.Snapshot, error) {
	return b.gh.Fetch()
}

// Agents lists herdr's agents with what each has used, from the configured source:
// dollars for omp agents from omp's session files, or tokens for Claude agents from
// Claude Code's logs.
func (b *liveBackend) Agents() ([]herdr.Agent, error) {
	list, err := herdr.ListAgents()
	for i := range list {
		a := &list[i]
		switch {
		case b.spend == config.SpendOmp && a.Kind == "omp" && a.SessionPath() != "":
			if c, err := b.meter.SessionCost(a.SessionPath()); err == nil {
				a.Cost = c
			}
		case b.claude != nil && a.Kind == "claude" && a.SessionID() != "":
			if n, err := b.claude.SessionTokens(a.SessionID()); err == nil {
				a.Tokens = n
			}
		}
	}
	return list, err
}

func (b *liveBackend) Tail(agent string, lines int) ([]string, error) {
	return herdr.AgentTail(agent, lines)
}
func (b *liveBackend) Limits() ([]omp.Limit, error)  { return omp.FetchLimits() }
func (b *liveBackend) GPT() ([]omp.Account, error)   { return fetchGPT(b.hasOmp) }
func (b *liveBackend) System() (system.Stats, error) { return system.Fetch() }

// Stats is the last 24 hours from the configured source.
func (b *liveBackend) Stats() (usage.Stats, error) {
	if b.spend != config.SpendClaudeCode {
		return omp.FetchStats(b.roots)
	}
	if b.claudeErr != nil {
		return usage.Stats{}, b.claudeErr
	}
	return b.claude.Stats(time.Now())
}

func (b *liveBackend) Start(ws, tab, dir, agent, kind, prompt string, args []string) error {
	pane, err := herdr.FreePane(ws, tab, dir)
	if err != nil {
		return err
	}
	return herdr.StartAgent(agent, kind, pane, prompt, args)
}

func (b *liveBackend) Readiness(ctx context.Context, repo string, number int) (github.Readiness, error) {
	return github.NewReadinessFetcher().Fetch(ctx, repo, number)
}

func (b *liveBackend) Prompt(agent, text string) error { return herdr.PromptAgent(agent, text) }
func (b *liveBackend) Focus(agent string) error        { return herdr.FocusAgent(agent) }
func (b *liveBackend) Close(pane string) error         { return herdr.ClosePane(pane) }
func (b *liveBackend) Notify(title, body string) error { return herdr.Notify(title, body) }
func (b *liveBackend) LatestRelease() (string, error)  { return github.LatestRelease(cutieRepo) }

// goos is runtime.GOOS; tests set it to cover both openers.
var goos = runtime.GOOS

// Open shows url in the default browser.
func (b *liveBackend) Open(url string) error {
	opener := "xdg-open"
	if goos == "darwin" {
		opener = "open"
	}
	return exec.Command(opener, url).Start()
}

// demoBackend serves the made-up data in demo.go and only pretends to act.
type demoBackend struct {
	mine, review []github.PR
	issues       []github.Issue
}

func newDemoBackend() *demoBackend {
	mine, review := demoPRs()
	return &demoBackend{mine: mine, review: review, issues: demoIssues()}
}

func (b *demoBackend) Snapshot() (github.Snapshot, error) {
	_, _, rate := demoUsage()
	return github.Snapshot{Login: "you", Mine: b.mine, Review: b.review, Issues: b.issues, Rate: rate}, nil
}
func (b *demoBackend) Agents() ([]herdr.Agent, error) {
	return demoAgents(b.mine, b.review, b.issues), nil
}
func (b *demoBackend) Tail(agent string, _ int) ([]string, error) { return demoTail(agent), nil }
func (b *demoBackend) Limits() ([]omp.Limit, error)               { l, _, _ := demoUsage(); return l, nil }
func (b *demoBackend) GPT() ([]omp.Account, error)                { return demoGPT(), nil }
func (b *demoBackend) Stats() (usage.Stats, error)                { _, s, _ := demoUsage(); return s, nil }
func (b *demoBackend) System() (system.Stats, error)              { return demoSystem(), nil }
func (b *demoBackend) Tasks(src tracker.Source) ([]tracker.Task, error) {
	return demoTasks(src), nil
}

// Readiness is never asked for in demo mode, which makes up each PR's details (see
// syncReadiness); an empty answer keeps a caller that does from reaching GitHub.
func (b *demoBackend) Readiness(context.Context, string, int) (github.Readiness, error) {
	return github.Readiness{}, nil
}

func (b *demoBackend) Start(_, _, _, _, _, _ string, _ []string) error { return nil }
func (b *demoBackend) Prompt(string, string) error                     { return nil }
func (b *demoBackend) Focus(string) error                              { return nil }
func (b *demoBackend) Close(string) error                              { return nil }
func (b *demoBackend) Notify(string, string) error                     { return nil }
func (b *demoBackend) Open(string) error                               { return nil }
func (b *demoBackend) LatestRelease() (string, error)                  { return "", nil }
