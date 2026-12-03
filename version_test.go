package main

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

// capture runs f with os.Stdout and os.Stderr going to files, and returns what each got.
func capture(t *testing.T, f func()) (stdout, stderr string) {
	t.Helper()
	dir := t.TempDir()
	out, _ := os.Create(filepath.Join(dir, "out"))
	errf, _ := os.Create(filepath.Join(dir, "err"))
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = out, errf
	defer func() { os.Stdout, os.Stderr = oldOut, oldErr }()
	f()
	o, _ := os.ReadFile(out.Name())
	e, _ := os.ReadFile(errf.Name())
	return string(o), string(e)
}

func args(t *testing.T, a ...string) {
	t.Helper()
	old := os.Args
	t.Cleanup(func() { os.Args = old })
	os.Args = append([]string{"cutie"}, a...)
}

func TestVersionFlag(t *testing.T) {
	for _, flag := range []string{"--version", "-v"} {
		ran, code := setup(t)
		args(t, flag)
		old := version
		version = "0.9.1"
		out, _ := capture(t, main)
		version = old
		if out != "cutie 0.9.1\n" || *ran || *code != -1 {
			t.Fatalf("%s: %q ran %v exit %d", flag, out, *ran, *code)
		}
	}
}

func TestBuildVersion(t *testing.T) {
	old, oldRead := version, readBuildInfo
	t.Cleanup(func() { version, readBuildInfo = old, oldRead })
	version = "1.2.3"
	if buildVersion() != "1.2.3" {
		t.Fatal("a release build reports its own version")
	}
	version = ""
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Main: debug.Module{Version: "v0.2.1-0.2026"}}, true
	}
	if buildVersion() != "v0.2.1-0.2026" {
		t.Fatal("go install builds report the module version")
	}
	readBuildInfo = func() (*debug.BuildInfo, bool) { return nil, false }
	if buildVersion() != "unknown" {
		t.Fatal("no build info, no version")
	}
}

// The demo's scripted agent is a subcommand; it fails outside a herdr pane.
func TestDemoAgentSubcommand(t *testing.T) {
	ran, code := setup(t)
	t.Setenv("HERDR_PANE_ID", "")
	args(t, "demo-agent", "fix-acme-api-418")
	if _, errOut := capture(t, main); *ran || *code != 1 || !strings.HasPrefix(errOut, "cutie demo-agent: demo-agent runs in a herdr pane") {
		t.Fatalf("outside herdr: exit %d %q", *code, errOut)
	}

	ran, code = setup(t)
	t.Setenv("HERDR_PANE_ID", "p1")
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Stdout: `{"result":{}}`})
	args(t, "demo-agent", "fix-acme-api-418", filepath.Join(t.TempDir(), "missing.prompt"))
	if _, errOut := capture(t, main); *code != 1 || !strings.Contains(errOut, "missing.prompt") {
		t.Fatalf("an unreadable prompt file: exit %d %q", *code, errOut)
	}

	ran, code = setup(t)
	t.Setenv("HERDR_PANE_ID", "p1")
	h = testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Stdout: `{"result":{}}`})
	stdin(t, "")
	args(t, "demo-agent", "fix-acme-api-418")
	if out, _ := capture(t, main); *ran || *code != -1 || !strings.Contains(out, "fix-acme-api-418") {
		t.Fatalf("finished agent: exit %d %q", *code, out)
	}
	if len(h.CallsWith("agent rename p1 fix-acme-api-418")) != 1 || len(h.CallsWith("--state idle")) != 1 {
		t.Fatalf("herdr calls %q", h.Calls())
	}
}

// stdin feeds s to os.Stdin for the test.
func stdin(t *testing.T, s string) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "stdin")
	if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(f)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = in
	t.Cleanup(func() { os.Stdin = old; in.Close() })
}

// Demo agents show the built-in prompts, so a broken prompt of your own does not stop the demo.
func TestDemoIgnoresYourPrompts(t *testing.T) {
	ran, _ := setup(t)
	path := filepath.Join(state.Dir(), "prompts", "fix-start.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{{ broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CUTIE_DEMO", "1")
	if err := run(); err != nil || !*ran {
		t.Fatalf("demo: %v", err)
	}
}
