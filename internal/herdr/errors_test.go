package herdr

import (
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

func TestLabelFallsBackToKindAndPane(t *testing.T) {
	if got := (Agent{Kind: "claude", PaneID: "p3", Title: "⠏ ✳ 42"}).Label(); got != "claude p3" {
		t.Fatalf("label = %q", got)
	}
}

func TestStartsWithIconOnEmptyText(t *testing.T) {
	if startsWithIcon("") {
		t.Fatal("empty text has no icon")
	}
}

func TestHerdrFailureWithoutJSONBody(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Match: "agent list", Stderr: "socket refused", Exit: 1})
	_, err := ListAgents()
	if err == nil || IsCode(err, "") || !strings.Contains(err.Error(), "socket refused") {
		t.Fatalf("err = %v", err)
	}
}

func TestHerdrUndecodableAnswer(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Match: "agent list", Stdout: "not json"})
	if _, err := ListAgents(); err == nil || !strings.HasPrefix(err.Error(), "herdr agent: decoding") {
		t.Fatalf("err = %v", err)
	}
}

func TestAgentTailFailure(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Match: "agent read", Exit: 1})
	if _, err := AgentTail("a", 3); err == nil {
		t.Fatal("expected an error")
	}
}

func TestFreePaneFailures(t *testing.T) {
	ws := testutil.Rule{Match: "workspace list", Stdout: `{"result":{"workspaces":[{"workspace_id":"w1","label":"api"}]}}`}
	noWS := testutil.Rule{Match: "workspace list", Stdout: `{"result":{"workspaces":[]}}`}
	tabs := testutil.Rule{Match: "tab list", Stdout: `{"result":{"tabs":[{"tab_id":"t1","label":"fix #1"}]}}`}
	busy := testutil.Rule{Match: "pane list", Stdout: `{"result":{"panes":[{"pane_id":"p0","tab_id":"t1","agent":"claude"}]}}`}
	fail := func(match string) testutil.Rule { return testutil.Rule{Match: match, Exit: 1} }
	cases := map[string][]testutil.Rule{
		"workspace list":   {fail("workspace list")},
		"workspace create": {noWS, fail("workspace create")},
		"tab rename": {noWS, {Match: "workspace create", Stdout: `{"result":{"workspace":{"workspace_id":"w1"},"tab":{"tab_id":"t1"},"root_pane":{"pane_id":"p1"}}}`},
			fail("tab rename")},
		"tab list":   {ws, fail("tab list")},
		"pane list":  {ws, tabs, fail("pane list")},
		"tab create": {ws, tabs, busy, fail("tab create")},
	}
	for step, rules := range cases {
		t.Run(step, func(t *testing.T) {
			testutil.NewFake(t, testutil.BinDir(t), "herdr", rules...)
			if pane, err := FreePane("api", "fix #1", "/src/api"); err == nil || pane != "" {
				t.Fatalf("a failing %s should fail FreePane, got pane %q err %v", step, pane, err)
			}
		})
	}
}

func TestStartAgentRetriesThenGivesUp(t *testing.T) {
	old := retryDelay
	retryDelay = 0
	t.Cleanup(func() { retryDelay = old })
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr",
		testutil.Rule{Match: "agent start", Stderr: `{"error":{"code":"pane_not_ready","message":"shell starting"}}`, Exit: 1})

	err := StartAgent("a", "claude", "p1", "x", nil)
	if !IsCode(err, "pane_not_ready") {
		t.Fatalf("err = %v", err)
	}
	if n := len(h.CallsWith("agent start")); n != 5 {
		t.Fatalf("starts = %d, want 5 attempts", n)
	}
	if len(h.CallsWith("agent prompt")) != 0 {
		t.Fatal("no prompt after a failed start")
	}
}

func TestStartAgentReportsAnUnansweredQuestion(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "herdr",
		testutil.Rule{Match: "agent start", Stderr: `{"error":{"code":"agent_not_ready","message":"trust?"}}`, Exit: 1},
		testutil.Rule{Match: "agent wait", Stderr: `{"error":{"code":"timeout","message":"still waiting"}}`, Exit: 1},
	)
	err := StartAgent("fix-api-1", "claude", "p1", "x", nil)
	if err == nil || !strings.Contains(err.Error(), "fix-api-1 is waiting for you") || !IsCode(err, "timeout") {
		t.Fatalf("err = %v", err)
	}
}

func TestFocusAndClose(t *testing.T) {
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Stdout: `{"result":{}}`})
	if err := FocusAgent("a"); err != nil {
		t.Fatal(err)
	}
	if err := ClosePane("p9"); err != nil {
		t.Fatal(err)
	}
	c := h.Calls()
	if strings.Join(c[0], " ") != "agent focus a" || strings.Join(c[1], " ") != "pane close p9" {
		t.Fatalf("calls = %q", c)
	}
}
