// Package config reads cutie's settings from the environment.
package config

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Root        string        // folder that holds one clone per repo, named after the repo
	Interval    time.Duration // GitHub refresh interval
	Guard       float64       // pause watchers when the 5 hour Claude window passes this fraction
	WatchGap    time.Duration // minimum time between watcher runs
	AgentKind   string        // herdr agent kind started for PRs: omp, claude, codex, …
	HasOmp      bool          // omp is installed, so Claude usage and costs can be shown
	Demo        bool          // CUTIE_DEMO=1: made-up data, no GitHub, herdr or omp calls
	DemoHerdr   bool          // CUTIE_DEMO=herdr: made-up data, but real herdr panes with scripted agents
	NoAnimation bool          // CUTIE_NO_ANIMATION=1 keeps the header static

	// The task lists shown as tabs, from CUTIE_TRACKERS: GitHub issues (on by default),
	// ClickUp and Linear.
	Issues, ClickUp, Linear bool
	ClickUpToken            string // CLICKUP_API_TOKEN
	LinearKey               string // LINEAR_API_KEY
	// RepoMap is CUTIE_REPO_MAP: a ClickUp list, folder or space, or a Linear project or
	// team (lowercased name or ID) → the repo folder its tasks' agents work in.
	RepoMap map[string]string

	// Set by main, not the environment.
	Version      string // this build's version, e.g. v0.2.0
	ReleaseBuild bool   // a release binary (GoReleaser), so updates are downloaded, not go installed
}

// Load reads CUTIE_* variables, falling back to defaults.
func Load() (Config, error) {
	c := Config{
		Root:      os.Getenv("CUTIE_ROOT"),
		Interval:  60 * time.Second,
		Guard:     0.85,
		WatchGap:  30 * time.Minute,
		AgentKind: os.Getenv("CUTIE_AGENT"),
	}
	c.NoAnimation = os.Getenv("CUTIE_NO_ANIMATION") == "1"
	if c.Root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return c, err
		}
		c.Root = filepath.Join(home, "Development")
	}
	if c.AgentKind == "" {
		c.AgentKind = "omp"
	}
	_, err := exec.LookPath("omp")
	c.HasOmp = err == nil
	switch os.Getenv("CUTIE_DEMO") {
	case "1":
		c.Demo, c.HasOmp = true, true
	case "herdr":
		// It creates workspaces and panes, so it only runs inside herdr; use a throwaway
		// session (herdr --session cutie-demo) to keep them out of your own.
		if os.Getenv("HERDR_PANE_ID") == "" {
			return c, fmt.Errorf("CUTIE_DEMO=herdr runs inside a throwaway herdr session: start `herdr --session cutie-demo` and run it in a pane there")
		}
		c.Demo, c.DemoHerdr, c.HasOmp = true, true, true
	}

	if s := os.Getenv("CUTIE_INTERVAL"); s != "" {
		secs, err := strconv.Atoi(s)
		if err != nil || secs < 10 {
			return c, fmt.Errorf("CUTIE_INTERVAL must be a number of seconds ≥ 10, got %q", s)
		}
		c.Interval = time.Duration(secs) * time.Second
	}
	if s := os.Getenv("CUTIE_WATCH_MINUTES"); s != "" {
		mins, err := strconv.Atoi(s)
		if err != nil || mins < 1 {
			return c, fmt.Errorf("CUTIE_WATCH_MINUTES must be a number of minutes ≥ 1, got %q", s)
		}
		c.WatchGap = time.Duration(mins) * time.Minute
	}
	if s := os.Getenv("CUTIE_GUARD"); s != "" {
		pct, err := strconv.Atoi(s)
		if err != nil || pct < 1 || pct > 100 {
			return c, fmt.Errorf("CUTIE_GUARD must be a percentage 1–100, got %q", s)
		}
		c.Guard = float64(pct) / 100
	}
	if err := c.loadTrackers(); err != nil {
		return c, err
	}
	return c, nil
}

// loadTrackers reads CUTIE_TRACKERS, the keys of the trackers it turns on, and
// CUTIE_REPO_MAP. Demo mode shows every tracker on made-up tasks unless told otherwise.
func (c *Config) loadTrackers() error {
	list := os.Getenv("CUTIE_TRACKERS")
	if list == "" {
		list = "github"
		if c.Demo {
			list = "github,clickup,linear"
		}
	}
	for _, t := range strings.Split(list, ",") {
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "github":
			c.Issues = true
		case "clickup":
			c.ClickUp = true
		case "linear":
			c.Linear = true
		case "":
		default:
			return fmt.Errorf("CUTIE_TRACKERS: unknown tracker %q (use github, clickup and linear, comma-separated)", t)
		}
	}
	c.ClickUpToken, c.LinearKey = os.Getenv("CLICKUP_API_TOKEN"), os.Getenv("LINEAR_API_KEY")
	if !c.Demo {
		if c.ClickUp && c.ClickUpToken == "" {
			return fmt.Errorf("CUTIE_TRACKERS has clickup: set CLICKUP_API_TOKEN to a personal token (ClickUp → Settings → Apps)")
		}
		if c.Linear && c.LinearKey == "" {
			return fmt.Errorf("CUTIE_TRACKERS has linear: set LINEAR_API_KEY to a personal API key (Linear → Settings → Account → Security & access)")
		}
	}

	c.RepoMap = map[string]string{}
	for _, pair := range strings.Split(os.Getenv("CUTIE_REPO_MAP"), ",") {
		if strings.TrimSpace(pair) == "" {
			continue
		}
		place, repo, ok := strings.Cut(pair, "=")
		place, repo = strings.ToLower(strings.TrimSpace(place)), strings.TrimSpace(repo)
		if !ok || place == "" || repo == "" {
			return fmt.Errorf("CUTIE_REPO_MAP: %q is not place=repo (e.g. CUTIE_REPO_MAP=ENG=api,Billing=web)", pair)
		}
		c.RepoMap[place] = repo
	}
	if c.Demo && os.Getenv("CUTIE_REPO_MAP") == "" {
		// The made-up Linear teams map to the made-up repos; ClickUp lists ask for one.
		c.RepoMap = map[string]string{"api": "api", "web": "web"}
	}
	return nil
}
