package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/state"
)

func TestRepoDirMatchesRepositoryOwner(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	for _, owner := range []string{"other", "acme"} {
		dir := filepath.Join(root, owner, "api")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
			t.Fatalf("git init: %s: %v", out, err)
		}
		if out, err := exec.Command("git", "-C", dir, "remote", "add", "origin", "https://github.com/"+owner+"/api.git").CombinedOutput(); err != nil {
			t.Fatalf("git remote: %s: %v", out, err)
		}
	}
	m := model{cfg: config.Config{Folders: []config.Folder{{Path: root}}}}
	got, err := m.repoDir("acme/api", "api")
	if err != nil || got != filepath.Join(root, "acme", "api") {
		t.Fatalf("matched %q, %v", got, err)
	}
}

func TestRepoDirFindsAliasAndForkClones(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s: %v", args, out, err)
		}
	}
	alias, fork := filepath.Join(root, "api"), filepath.Join(root, "web")
	git("init", "-q", alias)
	git("-C", alias, "remote", "add", "origin", "git@github-work:acme/api.git")
	git("init", "-q", fork)
	git("-C", fork, "remote", "add", "origin", "https://github.com/me/web.git")
	git("-C", fork, "remote", "add", "upstream", "https://github.com/acme/web")
	m := model{cfg: config.Config{Folders: []config.Folder{{Path: root}}}}
	for name, want := range map[string]string{"api": alias, "web": fork} {
		if got, err := m.repoDir("acme/"+name, name); err != nil || got != want {
			t.Errorf("acme/%s: got %q, %v; want %q", name, got, err, want)
		}
	}
	if got, err := m.repoDir("other/api", "api"); err == nil {
		t.Errorf("other/api matched %q, a clone of acme/api", got)
	}
}

func TestMissingReviewCloneRequiresConfirmation(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	m.cfg.Demo = false
	m.cfg.Folders = []config.Folder{{Path: t.TempDir()}}
	m.review = []github.PR{{Repo: "acme/missing", RepoName: "missing", Number: 1, Status: github.StatusToReview}}
	m.cursor = 0
	m, cmd := press(t, m, "enter")
	if m.confirmClone != m.review[0].Key() || m.inflight[m.review[0].Key()] {
		t.Fatal("first enter must ask before starting a clone")
	}
	m, cmd = press(t, m, "enter")
	if cmd == nil || !m.inflight[m.review[0].Key()] {
		t.Fatal("confirmed clone was not started")
	}
	// Do not run cmd: it starts a real herdr agent.
}

func TestQueueKeepsReviewWhenCloneMissing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := taskModel(t, config.Config{}, tabReview)
	m.cfg.Demo = false
	m.cfg.Folders = []config.Folder{{Path: t.TempDir()}}
	p := github.PR{Repo: "acme/missing", RepoName: "missing", Number: 1, Status: github.StatusToReview}
	m.review = []github.PR{p}
	m.queue = state.Queue{p.Key()}
	m.refreshed = time.Now()
	m.agents = nil
	if cmd := m.runQueue(); cmd != nil {
		t.Fatal("queue started review without a clone")
	}
	if len(m.queue) != 1 || m.queue[0] != p.Key() || m.queueMissing != p.Key() {
		t.Fatal("queue lost the missing-clone review")
	}
}
