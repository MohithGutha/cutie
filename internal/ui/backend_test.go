package ui

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

const ok = `{"result":{}}`

func TestLiveBackendDelegatesToTheCLIs(t *testing.T) {
	home := testutil.Isolate(t)
	bin := testutil.BinDir(t)
	session := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(session, []byte(`{"type":"model_usage","usage":{"cost":{"total":2.5}}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	herdr := testutil.NewFake(t, bin, "herdr",
		testutil.Rule{Match: "agent list", Stdout: `{"result":{"agents":[
			{"name":"a","agent":"omp","pane_id":"p1","agent_session":{"kind":"path","value":"` + session + `"}},
			{"name":"b","agent":"omp","pane_id":"p2","agent_session":{"kind":"path","value":"/nope.jsonl"}},
			{"name":"c","agent":"claude","pane_id":"p3","agent_session":{"kind":"path","value":"` + session + `"}}]}}`},
		testutil.Rule{Match: "agent read", Stdout: "out\n"},
		testutil.Rule{Match: "workspace list", Stdout: `{"result":{"workspaces":[]}}`},
		testutil.Rule{Match: "workspace create", Stdout: `{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t"},"root_pane":{"pane_id":"p9"}}}`},
		testutil.Rule{Stdout: ok},
	)
	testutil.NewFake(t, bin, "gh", testutil.Rule{Match: "viewer { login }", Stdout: `{"data":{"viewer":{"login":"me"},"rateLimit":{},"mine":{"nodes":[]},"requested":{"nodes":[]},"reviewed":{"nodes":[]},"issues":{"nodes":[]}}}`})
	testutil.NewFake(t, bin, "omp",
		testutil.Rule{Match: "usage", Stdout: `{"reports":[]}`},
		testutil.Rule{Match: "stats", Stdout: `{"overall":{"totalCost":1}}`},
	)
	be := newBackend(config.Config{Folders: folders(filepath.Join(home, "src")), Spend: config.SpendOmp})

	if s, err := be.Snapshot(); err != nil || s.Login != "me" {
		t.Fatalf("snapshot %+v %v", s, err)
	}
	as, err := be.Agents()
	if err != nil || as[0].Cost != 2.5 || as[1].Cost != -1 || as[2].Cost != -1 {
		t.Fatalf("costs: omp session read, unreadable session unknown, non-omp unknown: %+v %v", as, err)
	}
	if lines, err := be.Tail("a", 5); err != nil || !reflect.DeepEqual(lines, []string{"out"}) {
		t.Fatalf("tail %q %v", lines, err)
	}
	if l, err := be.Limits(); err != nil || len(l) != 0 {
		t.Fatalf("limits %v %v", l, err)
	}
	if s, err := be.Stats(); err != nil || s.Cost != 1 {
		t.Fatalf("stats %+v %v", s, err)
	}
	if err := be.Start("api", "fix #1", "/src/api", "fix-acme_api-1", "claude", "go", []string{"--model", "x y"}); err != nil {
		t.Fatal(err)
	}
	if c := herdr.CallsWith("agent start"); len(c) != 1 || !strings.HasSuffix(strings.Join(c[0], "|"), "--pane|p9|--timeout|60000|--|--model|x y") {
		t.Fatalf("start = %q", c)
	}
	for _, err := range []error{be.Prompt("a", "hi"), be.Focus("a"), be.Close("p1"), be.Notify("t", "b")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{"agent prompt a hi", "agent focus a", "pane close p1", "notification show t --body b"} {
		if len(herdr.CallsWith(want)) != 1 {
			t.Errorf("no call %q", want)
		}
	}
}

func TestLiveStartFailsWhenNoPane(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Exit: 1})
	if err := newBackend(config.Config{}).Start("api", "t", "/d", "a", "claude", "p", nil); err == nil {
		t.Fatal("expected an error")
	}
}

func TestOpenUsesThePlatformOpener(t *testing.T) {
	bin := testutil.BinDir(t)
	mac := testutil.NewFake(t, bin, "open", testutil.Rule{})
	linux := testutil.NewFake(t, bin, "xdg-open", testutil.Rule{})
	old := goos
	t.Cleanup(func() { goos = old })
	be := newBackend(config.Config{})

	for _, os := range []string{"darwin", "linux"} {
		goos = os
		if err := be.Open("https://example.com/" + os); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, func() bool { return len(mac.Calls()) == 1 && len(linux.Calls()) == 1 })
	if mac.Calls()[0][0] != "https://example.com/darwin" || linux.Calls()[0][0] != "https://example.com/linux" {
		t.Fatalf("open %q xdg-open %q", mac.Calls(), linux.Calls())
	}
}

func TestDemoBackendPretends(t *testing.T) {
	be := newBackend(config.Config{Demo: true})
	s, _ := be.Snapshot()
	as, _ := be.Agents()
	l, _ := be.Limits()
	st, _ := be.Stats()
	if s.Login != "you" || len(s.Mine) == 0 || len(as) == 0 || len(l) == 0 || st.Cost == 0 {
		t.Fatalf("demo data missing: %+v %d %d %+v", s, len(as), len(l), st)
	}
	for _, name := range []string{"fix-acme_api-412", "rev-acme_api-409", "iss-acme_api-430"} {
		if tail, _ := be.Tail(name, 5); len(tail) == 0 {
			t.Errorf("no demo output for %s", name)
		}
	}
	for _, err := range []error{be.Start("", "", "", "", "", "", nil), be.Prompt("", ""), be.Focus(""), be.Close(""), be.Notify("", ""), be.Open("")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if r, err := be.Readiness(context.Background(), "acme/api", 1); err != nil || r.Title != "" {
		t.Fatalf("demo readiness %+v %v", r, err)
	}
}

// The PR detail's readiness comes from gh, through the backend, so tests can keep it away
// from GitHub.
func TestLiveBackendFetchesReadinessWithGh(t *testing.T) {
	testutil.Isolate(t)
	gh := testutil.NewFake(t, testutil.BinDir(t), "gh", testutil.Rule{Match: "graphql", Stderr: "HTTP 401: Bad credentials", Exit: 1})
	be := newBackend(config.Config{Folders: folders(t.TempDir()), Spend: config.SpendNone})
	if r, err := be.Readiness(context.Background(), "acme/api", 5); err != nil || r.Repo != "acme/api" || r.Number != 5 || !r.Incomplete() {
		t.Fatalf("readiness %+v, %v", r, err) // each failed part is marked in the answer
	}
	if len(gh.CallsWith("graphql")) == 0 {
		t.Fatalf("calls %q", gh.Calls())
	}
}

func TestLiveBackendSearchesWithTheConfiguredScope(t *testing.T) {
	gh := testutil.NewFake(t, testutil.BinDir(t), "gh",
		testutil.Rule{Match: "viewer { login }", Stdout: `{"data":{"viewer":{"login":"me"},"rateLimit":{},"mine":{"nodes":[]},"requested":{"nodes":[]},"reviewed":{"nodes":[]},"issues":{"nodes":[]}}}`})
	be := newBackend(config.Config{Owners: []string{"acme"}, NotRepos: []string{"acme/old"}})
	if _, err := be.Snapshot(); err != nil {
		t.Fatal(err)
	}
	if call := strings.Join(gh.Calls()[0], "|"); !strings.Contains(call, "issues=is:issue is:open assignee:@me archived:false user:acme -repo:acme/old") {
		t.Fatalf("gh call: %q", call)
	}
}

func TestClaudeCodeUsageSource(t *testing.T) {
	testutil.Isolate(t)
	logs := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", logs)
	id := "e548a5f3-0000"
	line := `{"type":"assistant","timestamp":"` + time.Now().UTC().Format(time.RFC3339) + `","requestId":"r","cwd":"/src/api","message":{"id":"m","model":"claude-opus-5","role":"assistant","usage":{"input_tokens":1,"output_tokens":2,"cache_creation_input_tokens":3,"cache_read_input_tokens":4}}}` + "\n"
	if err := os.MkdirAll(filepath.Join(logs, "projects", "-src-api"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(logs, "projects", "-src-api", id+".jsonl"), []byte(line), 0o644)
	testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Match: "agent list", Stdout: `{"result":{"agents":[
		{"name":"fix-acme_api-1","agent":"claude","pane_id":"p1","agent_session":{"kind":"id","value":"` + id + `"}},
		{"name":"b","agent":"claude","pane_id":"p2","agent_session":{"kind":"id","value":"unknown-0000"}},
		{"name":"c","agent":"omp","pane_id":"p3","agent_session":{"kind":"path","value":"/nope.jsonl"}}]}}`})

	be := newBackend(config.Config{Folders: folders("/src"), Spend: config.SpendClaudeCode})
	s, err := be.Stats()
	if err != nil || s.Tokens != 10 || s.Priced() || s.Folders[0].Name != "api" {
		t.Fatalf("stats %+v err %v", s, err)
	}
	as, err := be.Agents()
	if err != nil || as[0].Tokens != 10 || as[1].Tokens != -1 || as[2].Cost != -1 {
		t.Fatalf("a Claude agent's tokens, unknown session unknown, omp cost not read: %+v %v", as, err)
	}

	omp := newBackend(config.Config{Folders: folders("/src"), Spend: config.SpendOmp})
	testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Match: "agent list", Stdout: `{"result":{"agents":[
		{"name":"a","agent":"claude","pane_id":"p1","agent_session":{"kind":"id","value":"` + id + `"}}]}}`})
	if as, _ := omp.Agents(); as[0].Tokens != -1 {
		t.Fatal("with omp as the source, Claude agents get no token count")
	}

	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("HOME", "")
	if _, err := newBackend(config.Config{Spend: config.SpendClaudeCode}).Stats(); err == nil {
		t.Fatal("no logs folder: the usage source reports why")
	}
}

func TestLiveBackendLooksUpCutiesLatestRelease(t *testing.T) {
	testutil.Isolate(t)
	gh := testutil.NewFake(t, testutil.BinDir(t), "gh", testutil.Rule{Match: "releases/latest", Stdout: "v0.3.0\n"})
	be := newBackend(config.Config{Folders: folders(t.TempDir()), Spend: config.SpendNone})
	if tag, err := be.LatestRelease(); err != nil || tag != "v0.3.0" {
		t.Fatalf("tag %q %v", tag, err)
	}
	if len(gh.CallsWith("repos/"+cutieRepo+"/releases/latest")) != 1 {
		t.Fatalf("calls %q", gh.Calls())
	}
}

// The PR detail asks the backend for a PR's readiness, so tests stay off GitHub.
func TestThePRDetailAsksTheBackendForReadiness(t *testing.T) {
	m, _ := fixture(t)
	m = cursorTo(t, keys(t, m, "2"), isPR(5))
	m.readinessToken = "" // ask again, and wait for the answer this time
	m = feed(t, m, m.syncReadiness()())
	if m.readinessError != "no GitHub in tests" {
		t.Fatalf("readiness error %q", m.readinessError)
	}
}
