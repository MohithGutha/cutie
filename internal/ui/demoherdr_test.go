package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

// demoSetup isolates a CUTIE_DEMO=herdr test: temp files in a temp folder, a fixed
// cutie binary path, instant transcripts and a short start wait.
func demoSetup(t *testing.T) (tmp string) {
	t.Helper()
	testutil.Isolate(t)
	tmp = t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("HERDR_PANE_ID", "me")
	oldPause, oldWait, oldExe := demoPause, demoStartWait, executable
	t.Cleanup(func() { demoPause, demoStartWait, executable = oldPause, oldWait, oldExe })
	demoPause = func(time.Duration) {}
	demoStartWait = 5 * time.Second
	executable = func() (string, error) { return "/opt/cutie", nil }
	return tmp
}

func agentsJSON(names ...string) string {
	var l []string
	for i, n := range names {
		l = append(l, `{"name":"`+n+`","agent":"omp","agent_status":"working","pane_id":"p`+string(rune('a'+i))+`"}`)
	}
	return `{"result":{"agents":[` + strings.Join(l, ",") + `]}}`
}

var demoSeeds = []string{"fix-acme_api-412", "rev-acme_api-409", "fix-acme_api-418", "iss-acme_api-430"}

func TestDemoHerdrStartsTheDemoAgentsOnce(t *testing.T) {
	tmp := demoSetup(t)
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr",
		testutil.Rule{Match: "agent list", Stdout: agentsJSON("fix-acme_api-418"), Once: true}, // left from an earlier run
		testutil.Rule{Match: "agent list", Stdout: agentsJSON(append(demoSeeds, "someone-else")...)},
		testutil.Rule{Match: "workspace list", Stdout: `{"result":{"workspaces":[]}}`},
		testutil.Rule{Match: "workspace create", Stdout: `{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t"},"root_pane":{"pane_id":"p9"}}}`},
		testutil.Rule{Stdout: ok},
	)
	be := newBackend(config.Config{Demo: true, DemoHerdr: true})
	if _, isDemoHerdr := be.(*demoHerdrBackend); !isDemoHerdr {
		t.Fatalf("backend %T", be)
	}
	as, err := be.Agents()
	if err != nil || len(as) != 5 {
		t.Fatalf("agents %+v %v", as, err)
	}
	costs := map[string]float64{}
	for _, a := range as {
		costs[a.Name] = a.Cost
	}
	if costs["fix-acme_api-412"] != 3.12 || costs["rev-acme_api-409"] != 1.48 || costs["iss-acme_api-430"] != 0.87 || costs["someone-else"] != 0.21 {
		t.Fatalf("costs %v", costs)
	}
	runs := h.CallsWith("pane run")
	if len(runs) != 3 {
		t.Fatalf("the three seeds not running are started: %q", runs)
	}
	if got := runs[0][3]; got != "clear; '/opt/cutie' demo-agent fix-acme_api-412" {
		t.Fatalf("command %q", got)
	}
	if c := h.CallsWith("workspace create --cwd " + tmp + " --label acme/api"); len(c) != 3 {
		t.Fatalf("workspaces labelled owner/repo, in the temp folder: %q", h.CallsWith("workspace create"))
	}
	if _, err := be.Agents(); err != nil || len(h.CallsWith("pane run")) != 3 {
		t.Fatal("seeds start on the first call only")
	}
}

func TestDemoHerdrStartWritesThePrompt(t *testing.T) {
	tmp := demoSetup(t)
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr",
		testutil.Rule{Match: "agent list", Stdout: agentsJSON("rev-acme_web-240")},
		testutil.Rule{Match: "workspace list", Stdout: `{"result":{"workspaces":[]}}`},
		testutil.Rule{Match: "workspace create", Stdout: `{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t"},"root_pane":{"pane_id":"p9"}}}`},
		testutil.Rule{Stdout: ok},
	)
	be := newDemoHerdrBackend()
	if err := be.Start("acme/web", "review #240", "/src/web", "rev-acme_web-240", "claude", "Review it. Copilot: wait.", []string{"--ignored"}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(tmp, "cutie-demo-rev-acme_web-240.prompt")
	if b, err := os.ReadFile(file); err != nil || string(b) != "Review it. Copilot: wait." {
		t.Fatalf("prompt file %q %v", b, err)
	}
	if c := h.CallsWith("pane run p9"); len(c) != 1 || c[0][3] != "clear; '/opt/cutie' demo-agent rev-acme_web-240 '"+file+"'" {
		t.Fatalf("run %q", h.CallsWith("pane run"))
	}
	if len(h.CallsWith("--cwd /src/web")) != 1 {
		t.Fatal("a given folder is used")
	}
}

func TestDemoHerdrFailures(t *testing.T) {
	pane := testutil.Rule{Match: "workspace list", Stdout: `{"result":{"workspaces":[]}}`}
	created := testutil.Rule{Match: "workspace create", Stdout: `{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t"},"root_pane":{"pane_id":"p9"}}}`}
	renamed := testutil.Rule{Match: "tab rename", Stdout: ok}
	fail := func(match string) testutil.Rule { return testutil.Rule{Match: match, Stderr: "boom", Exit: 1} }
	cases := []struct {
		name  string
		rules []testutil.Rule
		setup func(tmp string)
		want  string
	}{
		{"no pane", []testutil.Rule{fail("workspace list")}, nil, "boom"},
		{"no binary", []testutil.Rule{pane, created, renamed}, func(string) {
			executable = func() (string, error) { return "", errors.New("no executable") }
		}, "no executable"},
		{"prompt not written", []testutil.Rule{pane, created, renamed}, func(tmp string) { os.Setenv("TMPDIR", filepath.Join(tmp, "missing")) }, "cutie-demo-x.prompt"},
		{"run fails", []testutil.Rule{pane, created, renamed, fail("pane run")}, nil, "boom"},
		{"list fails", []testutil.Rule{pane, created, fail("agent list"), {Stdout: ok}}, nil, "boom"},
		{"never listed", []testutil.Rule{pane, created, {Match: "agent list", Stdout: agentsJSON("other")}, {Stdout: ok}}, func(string) {
			demoStartWait = 0
		}, "x did not start in pane p9"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tmp := demoSetup(t)
			testutil.NewFake(t, testutil.BinDir(t), "herdr", c.rules...)
			if c.setup != nil {
				c.setup(tmp)
			}
			if err := newDemoHerdrBackend().Start("acme/x", "fix #1", "", "x", "omp", "p", nil); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}

	t.Run("agents", func(t *testing.T) {
		demoSetup(t)
		testutil.NewFake(t, testutil.BinDir(t), "herdr", fail("agent list"))
		be := newDemoHerdrBackend()
		for range 2 {
			if _, err := be.Agents(); err == nil {
				t.Fatal("a failed seed is reported on every call")
			}
		}
		demoSetup(t)
		testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Match: "agent list", Stdout: agentsJSON()}, fail("workspace list"))
		if _, err := newDemoHerdrBackend().Agents(); err == nil {
			t.Fatal("a seed that cannot start is reported")
		}
	})
}

func TestDemoHerdrDelegatesToHerdr(t *testing.T) {
	demoSetup(t)
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Match: "agent read", Stdout: "line\n"}, testutil.Rule{Stdout: ok})
	be := newDemoHerdrBackend()
	if l, err := be.Tail("a", 3); err != nil || len(l) != 1 || l[0] != "line" {
		t.Fatalf("tail %q %v", l, err)
	}
	for _, err := range []error{be.Prompt("a", "hi"), be.Focus("a"), be.Close("p1"), be.Notify("t", "b")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{"agent read a", "agent prompt a hi", "agent focus a", "pane close p1", "notification show t --body b"} {
		if len(h.CallsWith(want)) != 1 {
			t.Errorf("no call %q", want)
		}
	}
	if tag, err := be.LatestRelease(); tag != "" || err != nil {
		t.Fatal("the demo never looks for releases")
	}
}

// runAgent runs the scripted agent name with prompt and the lines of input on stdin,
// and returns what it printed, without colours.
func runAgent(t *testing.T, name, prompt, input string) (string, *testutil.Fake, error) {
	t.Helper()
	demoSetup(t)
	t.Setenv("HERDR_PANE_ID", "p1")
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Stdout: ok})
	promptFile := ""
	if prompt != "" {
		promptFile = filepath.Join(t.TempDir(), "prompt")
		if err := os.WriteFile(promptFile, []byte(prompt), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")
	if err := os.WriteFile(in, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	inF, _ := os.Open(in)
	outF, _ := os.Create(out)
	oldIn, oldOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = inF, outF
	err := RunDemoAgent(name, promptFile)
	os.Stdin, os.Stdout = oldIn, oldOut
	inF.Close()
	outF.Close()
	b, _ := os.ReadFile(out)
	return ansi.Strip(string(b)), h, err
}

func TestScriptedAgents(t *testing.T) {
	out, h, err := runAgent(t, "fix-acme_api-418", "Fix it", "")
	if err != nil || !strings.Contains(out, "π omp · fix-acme_api-418") || !strings.Contains(out, "❯ Fix it") || !strings.Contains(out, "● Committed 2 changes") {
		t.Fatalf("finished agent: %v\n%s", err, out)
	}
	if len(h.CallsWith("agent rename p1 fix-acme_api-418")) != 1 || len(h.CallsWith("report-agent p1 --source cutie --agent omp --state idle --message done")) != 1 {
		t.Fatalf("calls %q", h.Calls())
	}

	out, h, _ = runAgent(t, "fix-acme_api-412", "", "switch to autopilot\n")
	if !strings.Contains(out, "thinking…") || !strings.Contains(out, "❯ switch to autopilot\n● Noted.") || strings.Contains(out, "❯ Fix") {
		t.Fatalf("working agent answers later prompts:\n%s", out)
	}
	if len(h.CallsWith("--state idle")) != 0 {
		t.Fatal("a working agent stays working")
	}

	if out, _, _ = runAgent(t, "iss-acme_infra-110", "", ""); !strings.Contains(out, "terraform validate ok") {
		t.Fatalf("the infra issue has its own lines:\n%s", out)
	}
	if out, _, _ = runAgent(t, "iss-acme_api-430", "", ""); !strings.Contains(out, "Added a token bucket") {
		t.Fatalf("other issues show issue work:\n%s", out)
	}
}

func TestScriptedReviews(t *testing.T) {
	out, h, _ := runAgent(t, "rev-acme_api-409", "Review. Autopilot: act without waiting for me.", "")
	for _, want := range []string{"search/index.go:51", "Verdict: request changes, 3 comments", "✈ Autopilot: posting without asking",
		"Posted the review on acme/api#409: request changes, 3 comments", "Opened acme/api#436: flush the search index on shutdown"} {
		if !strings.Contains(out, want) {
			t.Fatalf("autopilot lacks %q:\n%s", want, out)
		}
	}
	if len(h.CallsWith("--state blocked")) != 0 {
		t.Fatal("autopilot never waits")
	}

	out, h, _ = runAgent(t, "rev-acme_web-240", "Review. Copilot: draft.", "maybe later\ny\n")
	for _, want := range []string{"✋ Copilot: post this review", "Kept as a draft", "Posted the review on acme/web#240: approve, 2 comments", "Opened acme/web#436: keep at least one admin"} {
		if !strings.Contains(out, want) {
			t.Fatalf("copilot lacks %q:\n%s", want, out)
		}
	}
	if len(h.CallsWith("--state blocked --message waiting for your OK")) != 1 || len(h.CallsWith("--state working --message posting")) != 1 {
		t.Fatalf("copilot waits for you, then posts: %q", h.Calls())
	}

	if out, _, _ = runAgent(t, "rev-acme_api-409", "Copilot", "Autopilot: act now\n"); !strings.Contains(out, "❯ switched to autopilot") || !strings.Contains(out, "Posted the review") {
		t.Fatalf("switching mid-review posts:\n%s", out)
	}
	if out, _, _ = runAgent(t, "rev-acme_ops-7", "", ""); !strings.Contains(out, "no blocking issues; one naming nit") || !strings.Contains(out, "approve, 1 comments") {
		t.Fatalf("an unknown review has one nit:\n%s", out)
	}
}

func TestScriptedAgentErrors(t *testing.T) {
	demoSetup(t)
	t.Setenv("HERDR_PANE_ID", "")
	if err := RunDemoAgent("x", ""); err == nil || !strings.Contains(err.Error(), "CUTIE_DEMO=herdr") {
		t.Fatalf("outside herdr: %v", err)
	}
	t.Setenv("HERDR_PANE_ID", "p1")
	testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Match: "agent rename", Stderr: "no pane", Exit: 1}, testutil.Rule{Stdout: ok})
	if err := RunDemoAgent("x", ""); err == nil {
		t.Fatal("a failed rename stops the agent")
	}
	testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Stdout: ok})
	if err := RunDemoAgent("x", filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("an unreadable prompt file stops the agent")
	}
}
