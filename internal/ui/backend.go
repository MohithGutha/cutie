package ui

import (
	"os/exec"
	"runtime"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/claudecode"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/omp"
	"github.com/rohansharmasitoula/cutie/internal/usage"
)

// backend is everything the dashboard reads from or does to the outside world.
// The live one talks to gh, herdr and omp; the demo one serves made-up data.
// Calls run inside tea.Cmd goroutines, one poll of each kind at a time.
type backend interface {
	Snapshot() (github.Snapshot, error)
	Agents() ([]herdr.Agent, error)
	Tail(agent string, lines int) ([]string, error)
	Limits() ([]omp.Limit, error)
	Stats() (usage.Stats, error)

	// Start opens a pane in workspace ws, tab tab (rooted at dir) and starts the agent
	// with args on its command line.
	Start(ws, tab, dir, agent, kind, prompt string, args []string) error
	Prompt(agent, text string) error
	Focus(agent string) error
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
	b := &liveBackend{roots: roots, spend: cfg.Spend, gh: github.NewFetcher(cfg.SearchScope()), meter: omp.NewCostMeter()}
	if cfg.Spend == config.SpendClaudeCode {
		var dir string
		if dir, b.claudeErr = claudecode.Dir(); b.claudeErr == nil {
			b.claude = claudecode.NewReader(dir, roots)
		}
	}
	return b
}

type liveBackend struct {
	roots     []string
	spend     string             // the configured usage source
	claude    *claudecode.Reader // Claude Code's logs, when spend is claude-code
	claudeErr error              // why there is no reader, when spend is claude-code
	gh        *github.Fetcher
	meter     *omp.CostMeter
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
func (b *liveBackend) Limits() ([]omp.Limit, error) { return omp.FetchLimits() }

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
func (b *demoBackend) Tail(agent string, _ int) ([]string, error)      { return demoTail(agent), nil }
func (b *demoBackend) Limits() ([]omp.Limit, error)                    { l, _, _ := demoUsage(); return l, nil }
func (b *demoBackend) Stats() (usage.Stats, error)                     { _, s, _ := demoUsage(); return s, nil }
func (b *demoBackend) Start(_, _, _, _, _, _ string, _ []string) error { return nil }
func (b *demoBackend) Prompt(string, string) error                     { return nil }
func (b *demoBackend) Focus(string) error                              { return nil }
func (b *demoBackend) Close(string) error                              { return nil }
func (b *demoBackend) Notify(string, string) error                     { return nil }
func (b *demoBackend) Open(string) error                               { return nil }
func (b *demoBackend) LatestRelease() (string, error)                  { return "", nil }
