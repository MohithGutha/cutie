package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/testutil"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
)

// The task repo picker offers the repos of the clones in every configured folder,
// directly or one folder down: owner/name from the remote, once per repo, or the folder
// name of a clone without one. It shows each by its short name unless two share it.
func TestTaskPickerListsTheReposOfEveryFolder(t *testing.T) {
	m, _ := fixture(t) // clones of acme/api and acme/web in the first folder
	second := t.TempDir()
	gitClone(t, second, "docs")
	gitClone(t, second, "acme", "tool")
	gitClone(t, second, "again", "api") // acme/api once more: listed once
	other := mkdir(t, second, "home", "docs")
	mkdir(t, other, ".git")
	if err := os.WriteFile(filepath.Join(other, ".git", "config"), []byte("[remote \"origin\"]\n\turl = git@github.com:Other/docs.git\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bareClone(t, second, "scratch") // a clone without a remote
	mkdir(t, second, "notes")       // a plain folder is not a clone
	m.cfg.Folders = append(m.cfg.Folders, config.Folder{Path: second})
	if got, want := m.repoChoices(), []string{"Other/docs", "acme/api", "acme/docs", "acme/tool", "acme/web", "scratch"}; !slices.Equal(got, want) {
		t.Fatalf("choices %q, want %q", got, want)
	}
	m, _ = m.startTask(tracker.Task{Source: tracker.Linear, ID: "1", Ref: "ENG-1"})
	if _, keys := m.pickerFooter(); !strings.HasSuffix(ansi.Strip(keys), "Other/docs  api  acme/docs  tool  web  scratch") {
		t.Fatalf("picker shows %q", ansi.Strip(keys))
	}

	m.mode, m.pick = inputNone, nil
	m.cfg.Folders = []config.Folder{{Path: t.TempDir()}}
	task := tracker.Task{Source: tracker.Linear, ID: "1", Ref: "ENG-1"}
	m, _ = m.startTask(task)
	if m.pick != nil || !m.statusErr || m.status != "no clones in the configured folders to start ENG-1 in: add a folder in config.toml, or map it with CUTIE_REPO_MAP" {
		t.Fatalf("status %q", m.status)
	}
}

// A task mapped to a clone's folder name works in that repo's clone and herdr workspace,
// the ones its PRs use, and its prompt names the clone, so an agent opened at the
// folder's top (start_in = "folder") knows where to work.
func TestATaskWorksWhereItsReposPRsDo(t *testing.T) {
	m, fb := fixture(t)
	m.cfg.Folders[0].StartIn = config.StartInFolder
	m.cfg.RepoMap = map[string]string{"eng": "api"}
	m, cmd := m.startTask(tracker.Task{Source: tracker.Linear, ID: "1", Ref: "ENG-1", Title: "Do it", Places: []string{"ENG"}})
	if m.status != "starting lin-eng-1 in acme/api…" {
		t.Fatalf("status %q", m.status)
	}
	feed(t, m, cmd())
	m.startCmd(m.review[0], "")()
	if len(fb.starts) != 2 {
		t.Fatalf("starts %+v", fb.starts)
	}
	task, pr := fb.starts[0], fb.starts[1]
	if task.ws != "acme/api" || task.ws != pr.ws || task.dir != m.cfg.Folders[0].Path {
		t.Fatalf("task in %q at %q, PR in %q", task.ws, task.dir, pr.ws)
	}
	if clone := filepath.Join(m.cfg.Folders[0].Path, "api"); !strings.Contains(task.prompt, "Its clone is at "+clone+". ") {
		t.Fatalf("task prompt %q", task.prompt)
	}
}

// ownerRepo turns a task's folder name into the owner/name that opens the same clone:
// its best remote that leads back to it, else the folder name. An owner/name, a name
// with no clone and any name in demo mode stay as given.
func TestOwnerRepo(t *testing.T) {
	m, _ := fixture(t)
	root := m.cfg.Folders[0].Path
	bareClone(t, root, "scratch")
	withRemotes := func(name, remotes string) {
		t.Helper()
		d := mkdir(t, root, name, ".git")
		if err := os.WriteFile(filepath.Join(d, "config"), []byte(remotes), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	withRemotes("fork", "[remote \"origin\"]\n\turl = https://github.com/me/fork\n[remote \"upstream\"]\n\turl = https://github.com/acme/fork\n")
	// web-extras is a fork of web kept beside it: its upstream opens web, not it.
	withRemotes("web-extras", "[remote \"origin\"]\n\turl = https://github.com/acme/web-extras\n[remote \"upstream\"]\n\turl = https://github.com/acme/web\n")
	withRemotes("web-copy", "[remote \"origin\"]\n\turl = https://github.com/acme/web\n") // a second clone of web
	for in, want := range map[string]string{"api": "acme/api", "Other/x": "Other/x", "nope": "nope", "scratch": "scratch",
		"fork": "acme/fork", "me/fork": "me/fork", "web-extras": "acme/web-extras", "web-copy": "web-copy"} {
		if got := m.ownerRepo(in); got != want {
			t.Errorf("ownerRepo(%q) = %q, want %q", in, got, want)
		}
	}
	m.cfg.Demo = true // no clones in demo mode
	if got := m.ownerRepo("web"); got != "web" {
		t.Errorf("demo ownerRepo = %q", got)
	}
}

// A task named by a clone's folder works in that clone, even when one of its remotes is
// another clone's repo, and the picker offers both clones.
func TestATaskStaysInTheCloneItNames(t *testing.T) {
	m, fb := fixture(t)
	root := m.cfg.Folders[0].Path
	extras := mkdir(t, root, "web-extras", ".git")
	remotes := "[remote \"origin\"]\n\turl = https://github.com/acme/web-extras\n[remote \"upstream\"]\n\turl = https://github.com/acme/web\n"
	if err := os.WriteFile(filepath.Join(extras, "config"), []byte(remotes), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := m.repoChoices(); !slices.Equal(got, []string{"acme/api", "acme/web", "acme/web-extras"}) {
		t.Fatalf("choices %q", got)
	}
	m.cfg.RepoMap = map[string]string{"eng": "web-extras"}
	m, cmd := m.startTask(tracker.Task{Source: tracker.Linear, ID: "1", Ref: "ENG-1", Places: []string{"ENG"}})
	feed(t, m, cmd())
	want := filepath.Join(root, "web-extras")
	if len(fb.starts) != 1 || fb.starts[0].dir != want || fb.starts[0].ws != "acme/web-extras" || !strings.Contains(fb.starts[0].prompt, "Its clone is at "+want+". ") {
		t.Fatalf("starts %+v", fb.starts)
	}
}

// An issue's or task's agent line shows what the agent has used, as a PR's does.
func TestIssueAgentLineShowsItsUsage(t *testing.T) {
	m, _ := fixture(t)
	m.byName = map[string]herdr.Agent{"iss-acme_web-3": {Name: "iss-acme_web-3", Status: "working", Cost: 1.5}}
	m = cursorTo(t, keys(t, m, "3"), isIssue(3))
	_, l := m.detail(80)
	mustHave(t, "issue detail", lines(l), "● working · iss-acme_web-3 · $1.50")
}

// A confirmed clone runs its agent with the first folder's agent kind and arguments,
// the folder the clone goes into.
func TestAConfirmedCloneUsesTheFirstFoldersAgent(t *testing.T) {
	m, _ := fixture(t)
	herdrBin := testutil.NewFake(t, testutil.BinDir(t), "herdr",
		testutil.Rule{Match: "agent list", Stdout: `{"result":{"agents":[]}}`},
		testutil.Rule{Match: "workspace list", Stdout: `{"result":{"workspaces":[]}}`},
		testutil.Rule{Match: "workspace create", Stdout: `{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t"},"root_pane":{"pane_id":"p9"}}}`},
		testutil.Rule{Match: "agent start", Stderr: `{"error":{"code":"agent_not_ready","message":"trust?"}}`, Exit: 1},
		testutil.Rule{Match: "agent wait", Stderr: `{"error":{"code":"timeout","message":"still waiting"}}`, Exit: 1},
		testutil.Rule{Stdout: `{"result":{}}`},
	)
	m.cfg.Folders = []config.Folder{{Path: t.TempDir(), Agent: "codex", Args: []string{"--model", "x"}}, m.cfg.Folders[0]}
	m.review = []github.PR{{Repo: "acme/missing", RepoName: "missing", Number: 1, Author: "bob", Status: github.StatusToReview}}
	m = keys(t, cursorTo(t, keys(t, m, "2"), isPR(1)), "enter") // asks first
	m, cmd := m.activate()
	m = feed(t, m, cmd()) // run here: the fake herdr calls outlast the driver's wait
	c := herdrBin.CallsWith("agent start")
	if len(c) != 1 || !strings.HasSuffix(strings.Join(c[0], "|"), "cln-missing|--kind|codex|--pane|p9|--timeout|60000|--|--model|x") {
		t.Fatalf("start = %q", c)
	}
	if !m.statusErr || !strings.Contains(m.status, "starting clone agent") {
		t.Fatalf("status %q", m.status)
	}
}

// A reviewer started after its clone was made gets a prompt naming the new clone, so in
// a start_in = "folder" folder, where it opens at the folder's top, it knows where to look.
func TestAReviewClonedOnConfirmIsNamedInItsPrompt(t *testing.T) {
	m, fb := fixture(t)
	first := t.TempDir()
	testutil.NewFake(t, testutil.BinDir(t), "herdr",
		testutil.Rule{Match: "agent list", Stdout: `{"result":{"agents":[]}}`, Once: true},
		testutil.Rule{Match: "agent list", Stdout: `{"result":{"agents":[{"name":"cln-missing","agent_status":"idle","pane_id":"p9"}]}}`},
		testutil.Rule{Match: "workspace list", Stdout: `{"result":{"workspaces":[]}}`},
		testutil.Rule{Match: "workspace create", Stdout: `{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t"},"root_pane":{"pane_id":"p9"}}}`},
		testutil.Rule{Stdout: `{"result":{}}`},
	)
	m.cfg.Folders = []config.Folder{{Path: first, StartIn: config.StartInFolder}, m.cfg.Folders[0]}
	m.review = []github.PR{{Repo: "acme/missing", RepoName: "missing", Number: 1, Author: "bob", Status: github.StatusToReview,
		URL: "https://github.com/acme/missing/pull/1", Branch: "b", Base: "main"}}
	m = keys(t, cursorTo(t, keys(t, m, "2"), isPR(1)), "enter") // asks first
	m, cmd := m.activate()
	clone := filepath.Join(first, "acme", "missing")
	done := make(chan struct{})
	go func() { // the clone agent's work
		defer close(done)
		for _, args := range [][]string{{"init", "-q", clone}, {"-C", clone, "remote", "add", "origin", "https://github.com/acme/missing.git"},
			{"-C", clone, "-c", "user.email=a@b.c", "-c", "user.name=a", "commit", "-q", "--allow-empty", "-m", "x"}} {
			if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
				t.Errorf("git %v: %s", args, out)
			}
		}
	}()
	m = feed(t, m, cmd()) // run here: the clone outlasts the driver's wait
	<-done
	if len(fb.starts) != 1 {
		t.Fatalf("starts %+v, status %q", fb.starts, m.status)
	}
	real, err := filepath.EvalSymlinks(clone) // the clone check reports git's path: /private/var on macOS
	if err != nil {
		t.Fatal(err)
	}
	if s := fb.starts[0]; s.dir != first || !strings.Contains(s.prompt, "in the clone at "+real+" ") {
		t.Fatalf("reviewer at %q with prompt %q", s.dir, s.prompt)
	}
}

// A ClickUp list or Linear team keeps its whole name, slashes and all: only repo groups
// are shortened to the repo's name.
func TestTaskGroupsKeepTheirNames(t *testing.T) {
	task := func(id, group string) tracker.Task {
		return tracker.Task{Source: tracker.ClickUp, ID: id, Ref: "CU-" + id, Title: id, Group: group}
	}
	m := model{grouped: true, collapsed: map[string]bool{}, tab: tabClickUp, cfg: config.Config{ClickUp: true},
		tasks: map[tracker.Source][]tracker.Task{tracker.ClickUp: {task("a", "Q3/Q4 Roadmap"), task("b", "Bugs / Support")}}}
	var got []string
	for _, it := range m.items() {
		got = append(got, it.label)
	}
	if want := []string{"Bugs / Support", "Bugs / Support", "Q3/Q4 Roadmap", "Q3/Q4 Roadmap"}; !slices.Equal(got, want) {
		t.Fatalf("grouped labels %q, want %q", got, want)
	}
	m.grouped = false
	got = nil
	for _, it := range m.items() {
		got = append(got, it.label)
	}
	if want := []string{"Q3/Q4 Roadmap", "Bugs / Support"}; !slices.Equal(got, want) {
		t.Fatalf("ungrouped labels %q, want %q", got, want)
	}
}

// A task whose file cannot be saved does not start: its agent would have nothing to read.
func TestATaskThatCannotBeSavedDoesNotStart(t *testing.T) {
	m, fb := fixture(t)
	m.cfg.RepoMap = map[string]string{"eng": "api"}
	mkdir(t, state.Dir())
	if err := os.WriteFile(filepath.Join(state.Dir(), "tasks"), nil, 0o600); err != nil { // a file where the folder goes
		t.Fatal(err)
	}
	m, cmd := m.startTask(tracker.Task{Source: tracker.Linear, ID: "1", Ref: "ENG-1", Places: []string{"ENG"}})
	m = feed(t, m, cmd())
	if len(fb.starts) != 0 || !m.statusErr || !strings.Contains(m.status, "not a directory") {
		t.Fatalf("starts %d, status %q", len(fb.starts), m.status)
	}
}

// A start prompt that cannot be written stops a start at once, before any clone agent
// runs: the prompt is written for the path the clone will have.
func TestABadPromptStopsAStartBeforeCloning(t *testing.T) {
	m, fb := fixture(t)
	prompts := t.TempDir()
	if err := os.WriteFile(filepath.Join(prompts, "review-start.md"), []byte("Review {{.URL}} titled {{.Title}}. {{.Posting}}"), 0o644); err != nil {
		t.Fatal(err)
	}
	ps, err := agents.LoadPrompts(prompts) // it loads: .Title fails only when written
	if err != nil {
		t.Fatal(err)
	}
	m.prompts = ps
	herdrBin := testutil.NewFake(t, testutil.BinDir(t), "herdr", // a clone agent, if one were started, fails at once
		testutil.Rule{Stderr: `{"error":{"code":"agent_not_ready","message":"no"}}`, Exit: 1})
	m.cfg.Folders = []config.Folder{{Path: t.TempDir()}, m.cfg.Folders[0]}
	m.review = []github.PR{{Repo: "acme/missing", RepoName: "missing", Number: 1, Author: "bob", Status: github.StatusToReview}}
	m = keys(t, cursorTo(t, keys(t, m, "2"), isPR(1)), "enter") // asks first
	m, cmd := m.activate()
	m = feed(t, m, cmd())
	if len(herdrBin.Calls()) != 0 || len(fb.starts) != 0 || !m.statusErr || !strings.Contains(m.status, "can't evaluate field Title") {
		t.Fatalf("herdr calls %q, starts %d, status %q", herdrBin.Calls(), len(fb.starts), m.status)
	}
}

// bareClone makes a clone with no remotes at parts.
func bareClone(t *testing.T, parts ...string) string {
	t.Helper()
	d := mkdir(t, append(parts, ".git")...)
	if err := os.WriteFile(filepath.Join(d, "config"), []byte("[core]\n\tbare = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(d)
}

// A task mapped to a repo with no clone does not start: there is nowhere for it to work.
func TestATaskWithNoCloneDoesNotStart(t *testing.T) {
	m, fb := fixture(t)
	m.cfg.RepoMap = map[string]string{"eng": "nope"}
	m, cmd := m.startTask(tracker.Task{Source: tracker.Linear, ID: "1", Ref: "ENG-1", Places: []string{"ENG"}})
	m = feed(t, m, cmd())
	if len(fb.starts) != 0 || !m.statusErr || !strings.Contains(m.status, "no clone of nope in ") {
		t.Fatalf("starts %d, status %q", len(fb.starts), m.status)
	}
}
