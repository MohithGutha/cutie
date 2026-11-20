package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

// setup gives main a clean environment and records how it ends.
func setup(t *testing.T) (ran *bool, code *int) {
	t.Helper()
	for _, k := range []string{"CUTIE_ROOT", "CUTIE_AGENT", "CUTIE_INTERVAL", "CUTIE_WATCH_MINUTES", "CUTIE_GUARD", "CUTIE_DEMO", "CUTIE_CONFIG"} {
		t.Setenv(k, "")
	}
	testutil.Isolate(t)
	testutil.BinDir(t)
	ran, code = new(bool), new(int)
	*code = -1
	oldRun, oldExit := runUI, exit
	t.Cleanup(func() { runUI, exit = oldRun, oldExit })
	runUI = func(config.Config, agents.Prompts, state.Watches, state.Sizes) error { *ran = true; return nil }
	exit = func(c int) { *code = c }
	return ran, code
}

func TestMainStartsTheDashboard(t *testing.T) {
	ran, code := setup(t)
	main()
	if !*ran || *code != -1 {
		t.Fatalf("ran %v exit %d", *ran, *code)
	}
}

func TestMainExitsOnABadSetting(t *testing.T) {
	ran, code := setup(t)
	t.Setenv("CUTIE_INTERVAL", "1")
	main()
	if *ran || *code != 1 {
		t.Fatalf("ran %v exit %d", *ran, *code)
	}
}

func TestRunNamesTheFileThatFailedToLoad(t *testing.T) {
	cases := map[string]string{
		filepath.Join("prompts", "fix-start.md"): "loading prompts",
		"watches.json":                           "loading watches",
		"sizes.json":                             "loading sizes",
	}
	for file, want := range cases {
		t.Run(file, func(t *testing.T) {
			setup(t)
			path := filepath.Join(state.Dir(), file)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("{{ not valid"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := run(); err == nil || !strings.HasPrefix(err.Error(), want) {
				t.Fatalf("err = %v, want %q", err, want)
			}
		})
	}
}

func TestRunLoadsPromptsFromTheConfiguredFolder(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fix-start.md"), []byte("{{ broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(cfg, []byte("[prompts]\ndir = \""+dir+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CUTIE_CONFIG", cfg)
	if err := run(); err == nil || !strings.Contains(err.Error(), "loading prompts") {
		t.Fatalf("prompts.dir should be read: %v", err)
	}
}
