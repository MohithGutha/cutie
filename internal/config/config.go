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
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/rohansharmasitoula/cutie/internal/state"
)

type Config struct {
	Root       string        // folder that holds one clone per repo, named after the repo
	Interval   time.Duration // GitHub refresh interval
	Guard      float64       // pause watchers when the 5 hour Claude window passes this fraction
	WatchGap   time.Duration // minimum time between watcher runs
	AgentKind  string        // herdr agent kind started for PRs: omp, claude, codex, …
	PromptsDir string        // folder whose prompt files replace the built-in ones
	File       string        // the config file that was read; "" when there was none
	HasOmp     bool          // omp is installed, so Claude usage and costs can be shown
	Demo       bool          // CUTIE_DEMO=1: made-up data, no GitHub, herdr or omp calls
}

// fileSettings is the config file. Pointers tell a setting left out of the file from
// one set to zero, so a zero is checked rather than mistaken for "use the default".
type fileSettings struct {
	Agent struct {
		Kind *string `toml:"kind"`
	} `toml:"agent"`
	GitHub struct {
		IntervalSeconds *int `toml:"interval_seconds"`
	} `toml:"github"`
	Watch struct {
		IntervalMinutes *int `toml:"interval_minutes"`
		GuardPercent    *int `toml:"guard_percent"`
	} `toml:"watch"`
	Prompts struct {
		Dir *string `toml:"dir"`
	} `toml:"prompts"`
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
		Interval:   60 * time.Second,
		Guard:      0.85,
		WatchGap:   30 * time.Minute,
		AgentKind:  "omp",
		PromptsDir: filepath.Join(state.Dir(), "prompts"),
	}
	if err := c.loadFile(); err != nil {
		return c, err
	}
	if err := c.loadEnv(); err != nil {
		return c, err
	}
	if c.Root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return c, err
		}
		c.Root = filepath.Join(home, "Development")
	}
	_, err := exec.LookPath("omp")
	c.HasOmp = err == nil
	if os.Getenv("CUTIE_DEMO") == "1" {
		c.Demo, c.HasOmp = true, true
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

	if v := f.Agent.Kind; v != nil {
		if *v == "" {
			return bad("agent.kind", "an agent kind such as omp or claude", `""`)
		}
		c.AgentKind = *v
	}
	if v := f.GitHub.IntervalSeconds; v != nil {
		if *v < 10 {
			return bad("github.interval_seconds", "a number of seconds ≥ 10", *v)
		}
		c.Interval = time.Duration(*v) * time.Second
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
		c.PromptsDir = dir
	}
	c.File = path
	return nil
}

// resolve turns a path from the config file into an absolute one: "~" is your home
// folder, and a relative path is taken from the config file's folder.
func resolve(p, base string) (string, error) {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, strings.TrimPrefix(p, "~")), nil
	}
	if filepath.IsAbs(p) {
		return p, nil
	}
	return filepath.Join(base, p), nil
}

func (c *Config) loadEnv() error {
	if s := os.Getenv("CUTIE_ROOT"); s != "" {
		c.Root = s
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
	return nil
}
