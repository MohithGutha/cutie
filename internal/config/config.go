// Package config reads cutie's settings: built-in defaults, then the config file, then
// CUTIE_* environment variables, each overriding the one before.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/rohansharmasitoula/cutie/internal/state"
)

type Config struct {
	Folders     []Folder      // where clones live, searched in order; never empty after Load
	AgentArgs   []string      // extra arguments for every agent, unless its folder sets its own
	Interval    time.Duration // GitHub refresh interval
	Owners      []string      // only PRs and issues of these users or orgs; empty: all
	NotOwners   []string      // never these users or orgs
	NotRepos    []string      // never these repos, as owner/name
	Guard       float64       // pause watchers when the 5 hour Claude window passes this fraction
	WatchGap    time.Duration // minimum time between watcher runs
	AgentKind   string        // herdr agent kind started for PRs: omp, claude, codex, …
	PromptsDir  string        // folder whose prompt files replace the built-in ones
	Limits      string        // where the 5 hour and 7 day bars come from: LimitsOmp or LimitsNone
	Spend       string        // where 24h usage and agent usage come from: SpendOmp, SpendClaudeCode or SpendNone
	MaxAgents   int           // watchers and the review queue start no agent while cutie's own agents number this many; 0: no cap
	Autopilot   bool          // reviews.autopilot: m may switch a PR you review to autopilot, which posts without asking
	Priority    []string      // reviews.priority: GitHub users whose PRs you review go first in the review queue and the Review tab
	AutoQueue   bool          // reviews.auto_queue: new review requests from reviews.priority people join the review queue by themselves
	UpdateCheck bool          // updates.check: look up upstream cutie's latest release at start and every 12 hours
	File        string        // the config file that was read; "" when there was none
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
	Version string // this build's version, e.g. v0.2.0
}

// Folder is a folder holding clones, and how agents for its repos start.
type Folder struct {
	Path    string   // searched for clones: the folder itself, its folders and one level below those
	StartIn string   // StartInClone: an agent's tab opens in the clone; StartInFolder: at Path
	Agent   string   // agent kind for this folder's repos; "" uses Config.AgentKind
	Args    []string // agent arguments for this folder's repos; nil uses Config.AgentArgs
}

const (
	StartInClone  = "clone"
	StartInFolder = "folder"

	LimitsOmp  = "omp"
	LimitsNone = "none"

	SpendOmp        = "omp"         // omp's stats and session files: dollars, omp agents only
	SpendClaudeCode = "claude-code" // Claude Code's own logs: tokens, Claude agents
	SpendNone       = "none"
)

// AgentFor is the agent kind and arguments used for repos found in f.
func (c Config) AgentFor(f Folder) (kind string, args []string) {
	kind, args = c.AgentKind, c.AgentArgs
	if f.Agent != "" {
		kind = f.Agent
	}
	if f.Args != nil {
		args = f.Args
	}
	return kind, args
}

// agentSettings is an [agent] table, at the top or inside a folder. Args is a pointer
// so a folder's `args = []` (no arguments) differs from leaving args out (inherit).
type agentSettings struct {
	Kind *string   `toml:"kind"`
	Args *[]string `toml:"args"`
}

// fileSettings is the config file. Pointers tell a setting left out of the file from
// one set to zero, so a zero is checked rather than mistaken for "use the default".
type fileSettings struct {
	Agent  agentSettings `toml:"agent"`
	GitHub struct {
		IntervalSeconds *int     `toml:"interval_seconds"`
		IncludeOwners   []string `toml:"include_owners"`
		ExcludeOwners   []string `toml:"exclude_owners"`
		ExcludeRepos    []string `toml:"exclude_repos"`
	} `toml:"github"`
	Watch struct {
		IntervalMinutes *int `toml:"interval_minutes"`
		GuardPercent    *int `toml:"guard_percent"`
	} `toml:"watch"`
	Prompts struct {
		Dir *string `toml:"dir"`
	} `toml:"prompts"`
	Usage struct {
		Limits *string `toml:"limits"`
		Spend  *string `toml:"spend"`
	} `toml:"usage"`
	Agents struct {
		MaxRunning *int `toml:"max_running"`
	} `toml:"agents"`
	Reviews struct {
		Autopilot *bool    `toml:"autopilot"`
		AutoQueue *bool    `toml:"auto_queue"`
		Priority  []string `toml:"priority"`
	} `toml:"reviews"`
	Updates struct {
		Check *bool `toml:"check"`
	} `toml:"updates"`
	Folders []struct {
		Path    *string       `toml:"path"`
		StartIn *string       `toml:"start_in"`
		Agent   agentSettings `toml:"agent"`
	} `toml:"folders"`
}

var (
	// "_" is in GitHub Enterprise Managed User logins (handle_shortcode).
	ownerName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,38}$`)
	repoName  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,38}/[A-Za-z0-9._-]{1,100}$`)
)

// SearchScope is the GitHub search qualifiers for the owner and repo filters, e.g.
// "user:acme user:me -repo:acme/old". GitHub ORs several user: qualifiers.
func (c Config) SearchScope() string {
	var q []string
	for _, o := range c.Owners {
		q = append(q, "user:"+o)
	}
	for _, o := range c.NotOwners {
		q = append(q, "-user:"+o)
	}
	for _, r := range c.NotRepos {
		q = append(q, "-repo:"+r)
	}
	return strings.Join(q, " ")
}

// Path is the config file Load reads: $CUTIE_CONFIG when set (explicit: it must exist),
// else config.toml in cutie's folder (optional).
func Path() (path string, explicit bool) {
	if p := os.Getenv("CUTIE_CONFIG"); p != "" {
		return p, true
	}
	return filepath.Join(state.Dir(), "config.toml"), false
}

// Load reads the defaults, the config file and the CUTIE_* variables, in that order.
func Load() (Config, error) {
	c := Config{
		Interval:    60 * time.Second,
		Guard:       0.85,
		WatchGap:    30 * time.Minute,
		AgentKind:   "omp",
		PromptsDir:  filepath.Join(state.Dir(), "prompts"),
		Limits:      LimitsOmp,
		Spend:       SpendOmp,
		MaxAgents:   4,
		UpdateCheck: true,
	}
	if err := c.loadFile(); err != nil {
		return c, err
	}
	if err := c.loadEnv(); err != nil {
		return c, err
	}
	if len(c.Folders) == 0 {
		home, err := os.UserHomeDir()
		if err != nil {
			return c, err
		}
		c.Folders = []Folder{{Path: filepath.Join(home, "Development"), StartIn: StartInClone}}
	}
	_, err := exec.LookPath("omp")
	c.HasOmp = err == nil
	switch os.Getenv("CUTIE_DEMO") {
	case "1": // the demos post nothing, so they show autopilot too
		c.Demo, c.HasOmp, c.Autopilot = true, true, true
	case "herdr":
		// It creates workspaces and panes, so it only runs inside herdr; use a throwaway
		// session (herdr --session cutie-demo) to keep them out of your own.
		if os.Getenv("HERDR_PANE_ID") == "" {
			return c, fmt.Errorf("CUTIE_DEMO=herdr runs inside a throwaway herdr session: start `herdr --session cutie-demo` and run it in a pane there")
		}
		c.Demo, c.DemoHerdr, c.HasOmp, c.Autopilot = true, true, true, true
	}
	if err := c.loadTrackers(); err != nil { // after CUTIE_DEMO, which shows every tracker
		return c, err
	}
	return c, nil
}

func (c *Config) loadFile() error {
	path, explicit := Path()
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) && !explicit {
		return nil
	}
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	var f fileSettings
	md, err := toml.Decode(string(b), &f)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if extra := md.Undecoded(); len(extra) > 0 {
		keys := make([]string, len(extra))
		for i, k := range extra {
			keys[i] = k.String()
		}
		return fmt.Errorf("%s: unknown setting(s): %s", path, strings.Join(keys, ", "))
	}
	bad := func(key, want string, got any) error {
		return fmt.Errorf("%s: %s must be %s, got %v", path, key, want, got)
	}

	kind, args, err := agentFrom(f.Agent, "agent", path)
	if err != nil {
		return err
	}
	if kind != "" {
		c.AgentKind = kind
	}
	if args != nil {
		c.AgentArgs = args
	}
	if v := f.GitHub.IntervalSeconds; v != nil {
		if *v < 10 {
			return bad("github.interval_seconds", "a number of seconds ≥ 10", *v)
		}
		c.Interval = time.Duration(*v) * time.Second
	}
	for _, list := range []struct {
		key    string
		values []string
		valid  *regexp.Regexp
		want   string
		dst    *[]string
	}{
		{"github.include_owners", f.GitHub.IncludeOwners, ownerName, "GitHub user or org names", &c.Owners},
		{"github.exclude_owners", f.GitHub.ExcludeOwners, ownerName, "GitHub user or org names", &c.NotOwners},
		{"github.exclude_repos", f.GitHub.ExcludeRepos, repoName, "repos written owner/name", &c.NotRepos},
		{"reviews.priority", f.Reviews.Priority, ownerName, "GitHub user names", &c.Priority},
	} {
		for _, v := range list.values {
			if !list.valid.MatchString(v) {
				return bad(list.key+" entries", list.want, fmt.Sprintf("%q", v))
			}
		}
		*list.dst = list.values
	}
	if v := f.Watch.IntervalMinutes; v != nil {
		if *v < 1 {
			return bad("watch.interval_minutes", "a number of minutes ≥ 1", *v)
		}
		c.WatchGap = time.Duration(*v) * time.Minute
	}
	if v := f.Watch.GuardPercent; v != nil {
		if *v < 1 || *v > 100 {
			return bad("watch.guard_percent", "a percentage 1–100", *v)
		}
		c.Guard = float64(*v) / 100
	}
	if v := f.Prompts.Dir; v != nil {
		if *v == "" {
			return bad("prompts.dir", "a folder", `""`)
		}
		dir, err := resolve(*v, filepath.Dir(path))
		if err != nil {
			return fmt.Errorf("%s: prompts.dir: %w", path, err)
		}
		// Prompt loading falls back to the built-ins for a file it does not find, so a
		// mistyped folder would drop every override without a word.
		info, err := os.Stat(dir)
		if err != nil {
			return fmt.Errorf("%s: prompts.dir: %w", path, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("%s: prompts.dir: %s is not a folder", path, dir)
		}
		c.PromptsDir = dir
	}
	if v := f.Usage.Limits; v != nil {
		if *v != LimitsOmp && *v != LimitsNone {
			return bad("usage.limits", `"omp" or "none"`, fmt.Sprintf("%q", *v))
		}
		c.Limits = *v
	}
	if v := f.Usage.Spend; v != nil {
		if *v != SpendOmp && *v != SpendClaudeCode && *v != SpendNone {
			return bad("usage.spend", `"omp", "claude-code" or "none"`, fmt.Sprintf("%q", *v))
		}
		c.Spend = *v
	}
	if v := f.Agents.MaxRunning; v != nil {
		if *v < 0 {
			return bad("agents.max_running", "0 (no cap) or more", *v)
		}
		c.MaxAgents = *v
	}
	if v := f.Reviews.Autopilot; v != nil {
		c.Autopilot = *v
	}
	if v := f.Reviews.AutoQueue; v != nil {
		c.AutoQueue = *v
	}
	if v := f.Updates.Check; v != nil {
		c.UpdateCheck = *v
	}
	for i, fs := range f.Folders {
		key := fmt.Sprintf("folders[%d]", i+1)
		if fs.Path == nil || *fs.Path == "" {
			return bad(key+".path", "the folder holding your clones", `""`)
		}
		dir, err := resolve(*fs.Path, filepath.Dir(path))
		if err != nil {
			return fmt.Errorf("%s: %s.path: %w", path, key, err)
		}
		folder := Folder{Path: dir, StartIn: StartInClone}
		if fs.StartIn != nil {
			if *fs.StartIn != StartInClone && *fs.StartIn != StartInFolder {
				return bad(key+".start_in", `"clone" or "folder"`, fmt.Sprintf("%q", *fs.StartIn))
			}
			folder.StartIn = *fs.StartIn
		}
		if folder.Agent, folder.Args, err = agentFrom(fs.Agent, key+".agent", path); err != nil {
			return err
		}
		c.Folders = append(c.Folders, folder)
	}
	c.File = path
	return nil
}

// agentFrom checks an [agent] table found at key in the config file at path. It returns
// "" and nil for settings the table leaves out.
func agentFrom(a agentSettings, key, path string) (kind string, args []string, err error) {
	if a.Kind != nil {
		if *a.Kind == "" {
			return "", nil, fmt.Errorf("%s: %s.kind must be an agent kind such as omp or claude, got \"\"", path, key)
		}
		kind = *a.Kind
	}
	if a.Args != nil {
		// herdr quotes each argument, so a shell would not expand "~/": cutie does.
		args = make([]string, len(*a.Args))
		for i, arg := range *a.Args {
			if args[i], err = expandHome(arg); err != nil {
				return "", nil, fmt.Errorf("%s: %s.args: %w", path, key, err)
			}
		}
	}
	return kind, args, nil
}

// expandHome replaces a leading "~/" (or a lone "~") with your home folder.
func expandHome(p string) (string, error) {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, strings.TrimPrefix(p, "~")), nil
}

// resolve turns a path from the config file into an absolute one: "~" is your home
// folder, and a relative path is taken from the config file's folder.
func resolve(p, base string) (string, error) {
	p, err := expandHome(p)
	if err != nil || filepath.IsAbs(p) {
		return p, err
	}
	return filepath.Join(base, p), nil
}

func (c *Config) loadEnv() error {
	if s := os.Getenv("CUTIE_ROOT"); s != "" {
		c.Folders = []Folder{{Path: s, StartIn: StartInClone}} // one folder, as before the config file
	}
	if s := os.Getenv("CUTIE_AGENT"); s != "" {
		c.AgentKind = s
	}
	if s := os.Getenv("CUTIE_INTERVAL"); s != "" {
		secs, err := strconv.Atoi(s)
		if err != nil || secs < 10 {
			return fmt.Errorf("CUTIE_INTERVAL must be a number of seconds ≥ 10, got %q", s)
		}
		c.Interval = time.Duration(secs) * time.Second
	}
	if s := os.Getenv("CUTIE_WATCH_MINUTES"); s != "" {
		mins, err := strconv.Atoi(s)
		if err != nil || mins < 1 {
			return fmt.Errorf("CUTIE_WATCH_MINUTES must be a number of minutes ≥ 1, got %q", s)
		}
		c.WatchGap = time.Duration(mins) * time.Minute
	}
	if s := os.Getenv("CUTIE_GUARD"); s != "" {
		pct, err := strconv.Atoi(s)
		if err != nil || pct < 1 || pct > 100 {
			return fmt.Errorf("CUTIE_GUARD must be a percentage 1–100, got %q", s)
		}
		c.Guard = float64(pct) / 100
	}
	c.NoAnimation = os.Getenv("CUTIE_NO_ANIMATION") == "1"
	return nil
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
