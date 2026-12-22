package clone

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseRepo(t *testing.T) {
	for _, ok := range []string{"acme/api", "Acme-Inc/my.repo_1", "a/b"} {
		if _, _, err := ParseRepo(ok); err != nil {
			t.Errorf("ParseRepo(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"", "acme", "acme/", "/api", "acme/api/x", "acme/..", "acme/.", "../api", "acme/api.git",
		"acme/-flag", "-acme/api", "acme/a b", "https://github.com/acme/api", "acme/api;rm", "acme/a\nb"} {
		if _, _, err := ParseRepo(bad); err == nil {
			t.Errorf("ParseRepo(%q) accepted", bad)
		}
	}
}

func TestTarget(t *testing.T) {
	root := t.TempDir()
	dir, err := Target(root, "acme", "api")
	if err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(root)
	if want := filepath.Join(real, "acme", "api"); dir != want {
		t.Fatalf("dir = %s, want %s", dir, want)
	}
	if _, err := os.Lstat(filepath.Join(root, "acme")); err == nil {
		t.Error("Target created the owner directory")
	}
	if _, err := Target("relative", "acme", "api"); err == nil {
		t.Error("relative root accepted")
	}
	if _, err := Target(filepath.Join(root, "missing"), "acme", "api"); err == nil {
		t.Error("missing root accepted")
	}
	// An existing target is never reused.
	if err := os.MkdirAll(filepath.Join(root, "acme", "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Target(root, "acme", "api"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("existing target: err = %v", err)
	}
	// A symlinked owner directory could point anywhere.
	other := t.TempDir()
	if err := os.Symlink(other, filepath.Join(root, "evil")); err != nil {
		t.Fatal(err)
	}
	if _, err := Target(root, "evil", "api"); err == nil {
		t.Error("symlinked owner dir accepted")
	}
}

func TestParseRemote(t *testing.T) {
	good := map[string]Remote{
		"https://github.com/acme/api.git":     {"github.com", "acme", "api"},
		"https://GitHub.com/acme/api":         {"github.com", "acme", "api"},
		"git@github.com:acme/api.git":         {"github.com", "acme", "api"},
		"ssh://git@github.com/acme/api.git":   {"github.com", "acme", "api"},
		"https://github.com/acme/api.git/":    {"github.com", "acme", "api"},
		"https://github.com/acme/my.repo.git": {"github.com", "acme", "my.repo"},
	}
	for in, want := range good {
		got, err := ParseRemote(in)
		if err != nil || got != want {
			t.Errorf("ParseRemote(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{
		"https://user:ghp_abcdefghijklmnopqrstuvwxyz0123456789@github.com/acme/api.git",
		"https://x-access-token@github.com/acme/api",
		"ssh://root@github.com/acme/api", "root@github.com:acme/api",
		"http://github.com/acme/api", "file:///tmp/acme/api", "/tmp/acme/api",
		"https://github.com/acme", "https://github.com/acme/api/extra", "https://github.com/acme/api?x=1",
	} {
		_, err := ParseRemote(bad)
		if err == nil {
			t.Errorf("ParseRemote(%q) accepted", bad)
		} else if strings.Contains(err.Error(), "ghp_") {
			t.Errorf("error leaks a token: %v", err)
		}
	}
}

func TestRedact(t *testing.T) {
	in := "fatal: https://user:hunter2@github.com/acme/api.git and ghp_abcdefghijklmnopqrstuvwxyz0123456789 and github_pat_11ABCDEFG0123456789_abcdefghijkl"
	got := Redact(in)
	for _, leak := range []string{"hunter2", "user:", "ghp_abc", "github_pat_11"} {
		if strings.Contains(got, leak) {
			t.Errorf("Redact left %q in %q", leak, got)
		}
	}
	if !strings.Contains(got, "github.com/acme/api.git") {
		t.Errorf("Redact removed too much: %q", got)
	}
}

func TestAgentName(t *testing.T) {
	for _, n := range []string{"api", "My.Repo", "x" + strings.Repeat("y", 100)} {
		got := AgentName(n)
		if len(got) > 32 || !strings.HasPrefix(got, "cln-") || strings.ContainsAny(got, ".ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
			t.Errorf("AgentName(%q) = %q", n, got)
		}
	}
}

// ---- verification against real git (local only, no network) ----

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir,
		"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// makeClone makes dir look like a finished clone of origin.
func makeClone(t *testing.T, dir, origin string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "init")
	git(t, dir, "remote", "add", "origin", origin)
}

func TestVerify(t *testing.T) {
	needGit(t)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	ok := filepath.Join(root, "acme", "api")
	makeClone(t, ok, "https://github.com/Acme/API.git")
	if err := Verify(ExecGit, DefaultHost, "acme", "api", ok); err != nil {
		t.Errorf("valid clone rejected: %v", err)
	}

	wrong := filepath.Join(root, "acme", "other")
	makeClone(t, wrong, "https://github.com/evil/api.git")
	if err := Verify(ExecGit, DefaultHost, "acme", "api", wrong); err == nil {
		t.Error("clone of another repo accepted")
	}

	creds := filepath.Join(root, "acme", "creds")
	makeClone(t, creds, "https://u:ghp_abcdefghijklmnopqrstuvwxyz0123456789@github.com/acme/creds.git")
	err := Verify(ExecGit, DefaultHost, "acme", "creds", creds)
	if err == nil || strings.Contains(err.Error(), "ghp_") {
		t.Errorf("credential remote: err = %v", err)
	}

	empty := filepath.Join(root, "acme", "empty") // a plain directory, e.g. a clone still starting
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Verify(ExecGit, DefaultHost, "acme", "empty", empty); err == nil {
		t.Error("empty directory accepted")
	}

	// A subfolder of some other work tree is not a clone of its own.
	sub := filepath.Join(ok, "sub", "api")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Verify(ExecGit, DefaultHost, "acme", "api", sub); err == nil {
		t.Error("directory inside another work tree accepted")
	}

	// An unfinished checkout (files missing) is not clean.
	if err := os.Remove(filepath.Join(ok, "f.txt")); err != nil {
		t.Fatal(err)
	}
	if err := Verify(ExecGit, DefaultHost, "acme", "api", ok); err == nil {
		t.Error("unclean work tree accepted")
	}

	link := filepath.Join(root, "link")
	if err := os.Symlink(wrong, link); err != nil {
		t.Fatal(err)
	}
	if err := Verify(ExecGit, DefaultHost, "acme", "other", link); err == nil {
		t.Error("symlinked target accepted")
	}
}

// ---- the workflow with a fake agent and clock ----

type fakeRunner struct {
	t       *testing.T
	script  []step // consumed one per AgentStatus call after start
	started bool
	closed  bool
	name    string
	prompt  string
	live    bool // an agent of that name is already running
	onStart func()
}

type step struct {
	status string // "" = agent gone
	effect func() // runs before the status is reported
}

func (f *fakeRunner) StartAgent(_ context.Context, name, dir, prompt string) (string, error) {
	f.started, f.name, f.prompt = true, name, prompt
	if f.onStart != nil {
		f.onStart()
	}
	return "w1:p1", nil
}

func (f *fakeRunner) AgentStatus(string) (string, bool, error) {
	if !f.started {
		return "working", f.live, nil
	}
	if len(f.script) == 0 {
		return "", false, nil
	}
	s := f.script[0]
	if len(f.script) > 1 {
		f.script = f.script[1:]
	}
	if s.effect != nil {
		s.effect()
	}
	return s.status, s.status != "", nil
}

func (f *fakeRunner) Close(string) error { f.closed = true; return nil }

// workflow builds a Workflow whose clock only moves when it sleeps.
func workflow(r Runner) Workflow {
	now := time.Unix(1_700_000_000, 0)
	return Workflow{
		Runner: r, Poll: time.Second, Grace: 5 * time.Second, Timeout: time.Minute,
		Now:   func() time.Time { return now },
		Sleep: func(_ context.Context, d time.Duration) error { now = now.Add(d); return nil },
	}
}

func TestEnsureStartsReviewerOnlyAfterVerifiedClone(t *testing.T) {
	needGit(t)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	want := filepath.Join(root, "acme", "api")
	r := &fakeRunner{t: t, script: []step{
		{status: "working"},
		{status: "working", effect: func() { makeClone(t, want, "git@github.com:acme/api.git") }},
		{status: "idle"},
	}}
	var reviewedIn string
	err := workflow(r).Ensure(context.Background(), root, "acme/api", "", func(dir string) error {
		if !r.started {
			t.Error("reviewer started before the clone agent")
		}
		reviewedIn = dir
		return nil
	})
	if err != nil || reviewedIn != want {
		t.Fatalf("Ensure: err = %v, reviewer dir = %q, want %q", err, reviewedIn, want)
	}
	if !r.closed {
		t.Error("clone pane not closed after success")
	}
	if r.name != "cln-api" || !strings.Contains(r.prompt, want) {
		t.Errorf("agent %q prompt %q", r.name, r.prompt)
	}
}

func TestEnsureNeverStartsReviewerOnFailure(t *testing.T) {
	needGit(t)
	cases := map[string]func(root string) []step{
		"agent claims done but nothing cloned": func(string) []step { return []step{{status: "working"}, {status: "done"}} },
		"agent gone without a clone":           func(string) []step { return []step{{status: "working"}, {status: ""}} },
		"wrong repo cloned": func(root string) []step {
			return []step{{status: "working", effect: func() {
				makeClone(t, filepath.Join(root, "acme", "api"), "https://github.com/evil/api.git")
			}}, {status: "idle"}}
		},
		"agent never settles": func(root string) []step { return []step{{status: "working"}} },
		"agent blocked":       func(root string) []step { return []step{{status: "blocked"}} },
	}
	for name, mk := range cases {
		t.Run(name, func(t *testing.T) {
			root, _ := filepath.EvalSymlinks(t.TempDir())
			r := &fakeRunner{t: t, script: mk(root)}
			called := false
			err := workflow(r).Ensure(context.Background(), root, "acme/api", "", func(string) error { called = true; return nil })
			if err == nil {
				t.Fatal("Ensure succeeded")
			}
			if called {
				t.Error("reviewer started despite failure")
			}
			if r.closed {
				t.Error("failed clone pane was closed; its output is the explanation")
			}
		})
	}
}

func TestSettledAgentGetsGraceBeforeFailing(t *testing.T) {
	needGit(t)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	want := filepath.Join(root, "acme", "api")
	// idle right after the prompt, then really working, then the clone lands.
	r := &fakeRunner{t: t, script: []step{
		{status: "idle"}, {status: "idle"}, {status: "working"},
		{status: "working", effect: func() { makeClone(t, want, "https://github.com/acme/api") }},
		{status: "idle"},
	}}
	if _, err := workflow(r).Clone(context.Background(), root, "acme/api"); err != nil {
		t.Fatal(err)
	}
}

func TestCloneRefusesExistingTargetAndRunningAgent(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	if err := os.MkdirAll(filepath.Join(root, "acme", "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &fakeRunner{t: t}
	if _, err := workflow(r).Clone(context.Background(), root, "acme/api"); err == nil || r.started {
		t.Errorf("existing target: err = %v, started = %v", err, r.started)
	}

	r = &fakeRunner{t: t, live: true}
	if _, err := workflow(r).Clone(context.Background(), root, "acme/web"); err == nil || r.started {
		t.Errorf("running agent: err = %v, started = %v", err, r.started)
	}
	if _, err := workflow(&fakeRunner{t: t}).Clone(context.Background(), root, "acme/../x"); err == nil {
		t.Error("invalid repo accepted")
	}
}

func TestEnsureChecksCallerSuppliedDirIdentity(t *testing.T) {
	needGit(t)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	other := filepath.Join(root, "api") // same folder name, different owner
	makeClone(t, other, "https://github.com/evil/api.git")
	r := &fakeRunner{t: t}
	called := false
	err := workflow(r).Ensure(context.Background(), root, "acme/api", other, func(string) error { called = true; return nil })
	if err == nil || called || r.started {
		t.Errorf("err = %v, reviewer = %v, clone agent = %v", err, called, r.started)
	}

	good := filepath.Join(root, "acme-api")
	makeClone(t, good, "https://github.com/acme/api.git")
	called = false
	if err := workflow(r).Ensure(context.Background(), root, "acme/api", good, func(d string) error { called = d == good; return nil }); err != nil || !called || r.started {
		t.Errorf("existing good clone: err = %v, reviewer = %v, clone agent = %v", err, called, r.started)
	}
}
