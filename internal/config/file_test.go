package config

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

func mkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

// writeConfig puts a config file at cutie's default location and returns its path.
func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(state.Dir(), "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func fresh(t *testing.T) string {
	t.Helper()
	clearEnv(t)
	home := testutil.Isolate(t)
	testutil.BinDir(t)
	return home
}

func TestFileSettingsApply(t *testing.T) {
	home := fresh(t)
	mkdir(t, filepath.Join(home, "my-prompts"))
	path := writeConfig(t, `
[agent]
kind = "claude"
[github]
interval_seconds = 30
[watch]
interval_minutes = 10
guard_percent = 70
[prompts]
dir = "~/my-prompts"
`)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Config{Folders: []Folder{{Path: filepath.Join(home, "Development"), StartIn: StartInClone}}, Interval: 30 * time.Second, Guard: 0.70, WatchGap: 10 * time.Minute,
		AgentKind: "claude", PromptsDir: filepath.Join(home, "my-prompts"), File: path, Limits: LimitsOmp, Spend: SpendOmp, MaxAgents: 4, UpdateCheck: true, Issues: true, RepoMap: map[string]string{}}
	if !reflect.DeepEqual(c, want) {
		t.Fatalf("got  %+v\nwant %+v", c, want)
	}
}

func TestEmptyFileChangesNothing(t *testing.T) {
	fresh(t)
	path := writeConfig(t, "# nothing set\n")
	c, err := Load()
	if err != nil || c.File != path || c.AgentKind != "omp" || c.Interval != time.Minute || c.Guard != 0.85 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestEnvWinsOverTheFile(t *testing.T) {
	fresh(t)
	writeConfig(t, "[agent]\nkind = \"claude\"\n[github]\ninterval_seconds = 30\n[watch]\ninterval_minutes = 10\nguard_percent = 70\n")
	t.Setenv("CUTIE_AGENT", "codex")
	t.Setenv("CUTIE_INTERVAL", "45")
	t.Setenv("CUTIE_WATCH_MINUTES", "3")
	t.Setenv("CUTIE_GUARD", "90")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.AgentKind != "codex" || c.Interval != 45*time.Second || c.WatchGap != 3*time.Minute || c.Guard != 0.90 {
		t.Fatalf("env should win: %+v", c)
	}
}

func TestConfigPathFromEnv(t *testing.T) {
	fresh(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "work.toml")
	mkdir(t, filepath.Join(dir, "prompts"))
	if err := os.WriteFile(path, []byte("[prompts]\ndir = \"prompts\"\n[agent]\nkind = \"claude\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CUTIE_CONFIG", path)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.File != path || c.AgentKind != "claude" || c.PromptsDir != filepath.Join(dir, "prompts") {
		t.Fatalf("a relative prompts.dir is taken from the config file's folder: %+v", c)
	}
}

func TestPromptsDirForms(t *testing.T) {
	home := fresh(t)
	mkdir(t, filepath.Join(home, "p"))
	abs := t.TempDir()
	for in, want := range map[string]string{"~": home, "~/p": filepath.Join(home, "p"), abs: abs} {
		writeConfig(t, "[prompts]\ndir = \""+in+"\"\n")
		if c, err := Load(); err != nil || c.PromptsDir != want {
			t.Errorf("dir %q: got %q err %v, want %q", in, c.PromptsDir, err, want)
		}
	}
}

func TestFileErrorsNameTheFileAndSetting(t *testing.T) {
	cases := map[string]string{
		"[agent]\nkind = \"\"\n":                  `agent.kind must be an agent kind such as omp or claude, got ""`,
		"[github]\ninterval_seconds = 5\n":        "github.interval_seconds must be a number of seconds ≥ 10, got 5",
		"[watch]\ninterval_minutes = 0\n":         "watch.interval_minutes must be a number of minutes ≥ 1, got 0",
		"[watch]\nguard_percent = 101\n":          "watch.guard_percent must be a percentage 1–100, got 101",
		"[watch]\nguard_percent = 0\n":            "watch.guard_percent must be a percentage 1–100, got 0",
		"[prompts]\ndir = \"\"\n":                 `prompts.dir must be a folder, got ""`,
		"[agent]\nknd = \"claude\"\n[x]\ny = 1\n": "unknown setting(s): agent.knd, x, x.y",
		"[github]\ninterval_seconds = \"60\"\n":   "interval_seconds",
		"[agent\n":                                "toml",
	}
	for body, want := range cases {
		fresh(t)
		path := writeConfig(t, body)
		_, err := Load()
		if err == nil || !strings.HasPrefix(err.Error(), path+": ") || !strings.Contains(err.Error(), want) {
			t.Errorf("file %q:\n got  %v\n want %s: …%s…", body, err, path, want)
		}
	}
}

func TestExplicitConfigMustExist(t *testing.T) {
	fresh(t)
	missing := filepath.Join(t.TempDir(), "nope.toml")
	t.Setenv("CUTIE_CONFIG", missing)
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), missing) {
		t.Fatalf("err = %v", err)
	}
}

func TestUnreadableConfig(t *testing.T) {
	fresh(t)
	if err := os.MkdirAll(filepath.Join(state.Dir(), "config.toml"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil || !strings.HasPrefix(err.Error(), "config: ") {
		t.Fatalf("a config path that is a folder cannot be read: %v", err)
	}
}

func TestEnvErrorsStillWinOverAGoodFile(t *testing.T) {
	fresh(t)
	writeConfig(t, "[github]\ninterval_seconds = 30\n")
	t.Setenv("CUTIE_INTERVAL", "2")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "CUTIE_INTERVAL") {
		t.Fatalf("err = %v", err)
	}
}

func TestHomeFolderInPromptsDirNeedsAHome(t *testing.T) {
	fresh(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "c.toml")
	os.WriteFile(path, []byte("[prompts]\ndir = \"~/p\"\n"), 0o644)
	t.Setenv("CUTIE_CONFIG", path)
	t.Setenv("CUTIE_ROOT", "/src")
	t.Setenv("HOME", "")
	if _, err := Load(); err == nil || !strings.HasPrefix(err.Error(), path+": prompts.dir: ") {
		t.Fatalf("err = %v", err)
	}
}

func TestPromptsDirMustBeAFolder(t *testing.T) {
	for name, make := range map[string]func(dir string){
		"missing": func(string) {},
		"a file": func(dir string) {
			if err := os.WriteFile(dir, nil, 0o644); err != nil {
				t.Fatal(err)
			}
		},
	} {
		home := fresh(t)
		dir := filepath.Join(home, "cutie-promts")
		make(dir)
		path := writeConfig(t, "[prompts]\ndir = \"~/cutie-promts\"\n")
		_, err := Load()
		if err == nil || !strings.HasPrefix(err.Error(), path+": prompts.dir: ") || !strings.Contains(err.Error(), dir) {
			t.Errorf("%s: err = %v, want %s: prompts.dir: …%s…", name, err, path, dir)
		}
	}
}

func TestTheDefaultPromptsFolderMayBeMissing(t *testing.T) {
	fresh(t)
	writeConfig(t, "[prompts]\n")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.PromptsDir); !os.IsNotExist(err) || c.PromptsDir != filepath.Join(state.Dir(), "prompts") {
		t.Fatalf("want the default folder, not there: %q %v", c.PromptsDir, err)
	}
}

// Enterprise Managed User logins are handle_shortcode.
func TestUnderscoreInUserAndOrgNames(t *testing.T) {
	fresh(t)
	writeConfig(t, `
[github]
include_owners = ["jane_acme"]
exclude_owners = ["bob_acme"]
exclude_repos = ["jane_acme/old"]
[reviews]
priority = ["jane_acme"]
`)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	got := [][]string{c.Owners, c.NotOwners, c.NotRepos, c.Priority}
	want := [][]string{{"jane_acme"}, {"bob_acme"}, {"jane_acme/old"}, {"jane_acme"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// README says to copy the example to start, so the copy must behave like no file.
func TestExampleConfigAsCopiedChangesNothing(t *testing.T) {
	fresh(t)
	none, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	example, err := filepath.Abs(filepath.Join("..", "..", "config.example.toml"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CUTIE_CONFIG", example)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.File != example {
		t.Fatalf("File = %q", c.File)
	}
	c.File = ""
	if !reflect.DeepEqual(c, none) {
		t.Fatalf("got  %+v\nwant %+v", c, none)
	}
}

// The commented-out settings must stay real ones: uncomment them all and load.
func TestExampleConfigExamplesLoad(t *testing.T) {
	home := fresh(t)
	b, err := os.ReadFile(filepath.Join("..", "..", "config.example.toml"))
	if err != nil {
		t.Fatal(err)
	}
	mkdir(t, filepath.Join(home, "cutie-prompts"))
	writeConfig(t, regexp.MustCompile(`(?m)^# ([a-z_]+ = |\[\[)`).ReplaceAllString(string(b), "$1"))
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.AgentKind != "claude" || c.Spend != SpendClaudeCode || c.PromptsDir != filepath.Join(home, "cutie-prompts") ||
		len(c.AgentArgs) == 0 || len(c.Owners) == 0 || len(c.NotOwners) == 0 || len(c.NotRepos) == 0 || len(c.Priority) == 0 || len(c.Folders) != 2 {
		t.Fatalf("%+v", c)
	}
}

func TestPathDefaultsToCutiesFolder(t *testing.T) {
	fresh(t)
	if p, explicit := Path(); p != filepath.Join(state.Dir(), "config.toml") || explicit {
		t.Fatalf("path %q explicit %v", p, explicit)
	}
}
