package herdr

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

const agentList = `{"result":{"agents":[
 {"name":"fix-api-1","agent":"claude","agent_status":"working","pane_id":"p1","cwd":"/src/api","terminal_title_stripped":"✳ Claude Code","agent_session":{"kind":"id","value":"abc"}},
 {"name":"","agent":"omp","agent_status":"idle","pane_id":"p2","terminal_title_stripped":"π ⠏  TOPIC: summary","agent_session":{"kind":"path","value":"/s/x.jsonl"}},
 {"name":"","agent":"claude","agent_status":"idle","pane_id":"me"}]}}`

func TestListAgentsSkipsOwnPaneAndMarksCostUnknown(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Match: "agent list", Stdout: agentList})
	t.Setenv("HERDR_PANE_ID", "me")

	got, err := ListAgents()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].PaneID != "p1" || got[1].PaneID != "p2" {
		t.Fatalf("agents = %+v", got)
	}
	for _, a := range got {
		if a.Cost != -1 {
			t.Fatalf("cost of %s = %v, want -1 (unknown)", a.PaneID, a.Cost)
		}
	}
	// Only omp-style sessions (kind "path") have a session file today; Claude's "id" does not.
	if got[0].SessionPath() != "" || got[1].SessionPath() != "/s/x.jsonl" {
		t.Fatalf("session paths: %q %q", got[0].SessionPath(), got[1].SessionPath())
	}
	if got[0].Label() != "fix-api-1" || got[1].Label() != "TOPIC: summary" {
		t.Fatalf("labels: %q %q", got[0].Label(), got[1].Label())
	}
}

func TestHerdrJSONErrorsKeepTheirCode(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "herdr",
		testutil.Rule{Match: "agent list", Stderr: `{"error":{"code":"server_unavailable","message":"no server"}}`, Exit: 1})
	_, err := ListAgents()
	if !IsCode(err, "server_unavailable") || !strings.Contains(err.Error(), "no server") {
		t.Fatalf("err = %v", err)
	}
}

func TestFreePaneCreatesWorkspaceWhenMissing(t *testing.T) {
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr",
		testutil.Rule{Match: "workspace list", Stdout: `{"result":{"workspaces":[{"workspace_id":"w9","label":"other"}]}}`},
		testutil.Rule{Match: "workspace create", Stdout: `{"result":{"workspace":{"workspace_id":"w1","label":"api"},"tab":{"tab_id":"t1"},"root_pane":{"pane_id":"p1"}}}`},
		testutil.Rule{Match: "tab rename", Stdout: `{"result":{}}`},
	)
	pane, err := FreePane("api", "fix #1", "/src/api")
	if err != nil || pane != "p1" {
		t.Fatalf("pane %q err %v", pane, err)
	}
	if c := h.CallsWith("workspace create"); len(c) != 1 || !reflect.DeepEqual(c[0], []string{"workspace", "create", "--cwd", "/src/api", "--label", "api", "--no-focus"}) {
		t.Fatalf("create = %q", c)
	}
	if c := h.CallsWith("tab rename"); len(c) != 1 || !reflect.DeepEqual(c[0], []string{"tab", "rename", "t1", "fix #1"}) {
		t.Fatalf("rename = %q", c)
	}
}

func TestFreePaneReusesAFreePaneInTheTab(t *testing.T) {
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr",
		testutil.Rule{Match: "workspace list", Stdout: `{"result":{"workspaces":[{"workspace_id":"w1","label":"api"}]}}`},
		testutil.Rule{Match: "tab list", Stdout: `{"result":{"tabs":[{"tab_id":"t0","label":"review #2"},{"tab_id":"t1","label":"fix #1"}]}}`},
		testutil.Rule{Match: "pane list", Stdout: `{"result":{"panes":[{"pane_id":"p0","tab_id":"t1","agent":"claude"},{"pane_id":"p5","tab_id":"t1","agent":""},{"pane_id":"p6","tab_id":"t0","agent":""}]}}`},
	)
	pane, err := FreePane("api", "fix #1", "/src/api")
	if err != nil || pane != "p5" {
		t.Fatalf("pane %q err %v, want the free pane of tab fix #1", pane, err)
	}
	if len(h.CallsWith("create")) != 0 {
		t.Fatal("nothing should be created")
	}
}

func TestFreePaneOpensATabWhenTheTabIsBusy(t *testing.T) {
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr",
		testutil.Rule{Match: "workspace list", Stdout: `{"result":{"workspaces":[{"workspace_id":"w1","label":"api"}]}}`},
		testutil.Rule{Match: "tab list", Stdout: `{"result":{"tabs":[{"tab_id":"t1","label":"fix #1"}]}}`},
		testutil.Rule{Match: "pane list", Stdout: `{"result":{"panes":[{"pane_id":"p0","tab_id":"t1","agent":"claude"}]}}`},
		testutil.Rule{Match: "tab create", Stdout: `{"result":{"tab":{"tab_id":"t2"},"root_pane":{"pane_id":"p7"}}}`},
	)
	pane, err := FreePane("api", "fix #1", "/src/api")
	if err != nil || pane != "p7" {
		t.Fatalf("pane %q err %v", pane, err)
	}
	if c := h.CallsWith("tab create"); len(c) != 1 || !reflect.DeepEqual(c[0], []string{"tab", "create", "--workspace", "w1", "--cwd", "/src/api", "--label", "fix #1", "--no-focus"}) {
		t.Fatalf("tab create = %q", c)
	}
}

func TestStartAgentStartsThenPrompts(t *testing.T) {
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr",
		testutil.Rule{Match: "agent start", Stdout: `{"result":{}}`},
		testutil.Rule{Match: "agent prompt", Stdout: `{"result":{}}`},
	)
	if err := StartAgent("fix-api-1", "claude", "p1", "do it", nil); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"agent", "start", "fix-api-1", "--kind", "claude", "--pane", "p1", "--timeout", "60000"},
		{"agent", "prompt", "fix-api-1", "do it"},
	}
	if got := h.Calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q\nwant %q", got, want)
	}
}

func TestStartAgentWaitsWhenTheAgentAsksAQuestionFirst(t *testing.T) {
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr",
		testutil.Rule{Match: "agent start", Stderr: `{"error":{"code":"agent_not_ready","message":"trust folder?"}}`, Exit: 1},
		testutil.Rule{Match: "agent wait", Stdout: `{"result":{}}`},
		testutil.Rule{Match: "agent prompt", Stdout: `{"result":{}}`},
	)
	if err := StartAgent("fix-api-1", "claude", "p1", "do it", nil); err != nil {
		t.Fatal(err)
	}
	if c := h.CallsWith("agent start"); len(c) != 1 {
		t.Fatalf("agent_not_ready must not be retried, got %d starts", len(c))
	}
	if c := h.CallsWith("agent wait"); len(c) != 1 || !reflect.DeepEqual(c[0], []string{"agent", "wait", "fix-api-1", "--until", "idle", "--timeout", "600000"}) {
		t.Fatalf("wait = %q", c)
	}
	if len(h.CallsWith("agent prompt")) != 1 {
		t.Fatal("the prompt should follow the wait")
	}
}

func TestAgentTailDropsAgentChrome(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Match: "agent read", Stdout: "first\n\n❯ prompt\n" +
		strings.Repeat("─", 20) + "\n status bar\nsecond\nthird\n"})
	got, err := AgentTail("a", 2)
	if err != nil || !reflect.DeepEqual(got, []string{"second", "third"}) {
		t.Fatalf("tail = %q err %v", got, err)
	}
}

func TestNotify(t *testing.T) {
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Match: "notification", Stdout: `{"result":{}}`})
	if err := Notify("cutie", "body"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(h.Calls()[0], []string{"notification", "show", "cutie", "--body", "body", "--sound", "request"}) {
		t.Fatalf("calls = %q", h.Calls())
	}
}

func TestStartAgentPassesArgsAfterADoubleDash(t *testing.T) {
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Stdout: `{"result":{}}`})
	if err := StartAgent("a", "claude", "p1", "go", []string{"--model", "x y"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"agent", "start", "a", "--kind", "claude", "--pane", "p1", "--timeout", "60000", "--", "--model", "x y"}
	if got := h.Calls()[0]; !reflect.DeepEqual(got, want) {
		t.Fatalf("start = %q\nwant  %q", got, want)
	}
}

func TestSessionIDAndUnknownTokens(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Match: "agent list", Stdout: agentList})
	t.Setenv("HERDR_PANE_ID", "me")
	got, err := ListAgents()
	if err != nil {
		t.Fatal(err)
	}
	if got[0].SessionID() != "abc" || got[1].SessionID() != "" || got[0].Tokens != -1 || got[1].Tokens != -1 {
		t.Fatalf("session ids %q %q, tokens %d %d", got[0].SessionID(), got[1].SessionID(), got[0].Tokens, got[1].Tokens)
	}
	if (Agent{}).SessionID() != "" {
		t.Fatal("no session, no id")
	}
}
