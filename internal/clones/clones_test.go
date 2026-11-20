package clones

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/config"
)

func TestRepoOf(t *testing.T) {
	cases := map[string]string{
		"https://github.com/acme/api.git":      "acme/api",
		"https://github.com/acme/api":          "acme/api",
		"https://github.com/acme/api/":         "acme/api",
		"https://user@github.com/Acme/API.git": "acme/api",
		"ssh://git@github.com:22/acme/api.git": "acme/api",
		"git@github.com:acme/api.git":          "acme/api",
		"git@ghe.example.com:team/sub/api.git": "sub/api",
		"https://github.com":                   "",
		"https://github.com/onlyowner":         "",
		"git@github.com:":                      "",
		"/srv/git/api.git":                     "",
		"":                                     "",
		"https://github.com/acme//":            "",
	}
	for url, want := range cases {
		if got := RepoOf(url); got != want {
			t.Errorf("RepoOf(%q) = %q, want %q", url, got, want)
		}
	}
}

// clone makes dir a git clone with the given remote URLs (none: a clone without remotes).
func clone(t *testing.T, dir string, urls ...string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "[core]\n\tbare = false\n[branch \"main\"]\n\tremote = origin\n"
	for i, u := range urls {
		cfg += "[remote \"r" + string(rune('0'+i)) + "\"]\n\turl = " + u + "\n\tfetch = +refs/heads/*:refs/remotes/r/*\n"
	}
	cfg += "[submodule \"x\"]\n\turl = https://github.com/not/a-remote\nnot a key value line\n"
	if err := os.WriteFile(filepath.Join(dir, ".git", "config"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func dirs(paths ...string) []config.Folder {
	out := make([]config.Folder, len(paths))
	for i, p := range paths {
		out[i] = config.Folder{Path: p, StartIn: config.StartInClone}
	}
	return out
}

func find(t *testing.T, folders []config.Folder, repo string) (string, config.Folder) {
	t.Helper()
	d, f, err := Find(folders, repo)
	if err != nil {
		t.Fatalf("Find(%s): %v", repo, err)
	}
	return d, f
}

func TestARemoteMatchBeatsAFolderName(t *testing.T) {
	work, personal := t.TempDir(), t.TempDir()
	clone(t, filepath.Join(work, "docs"), "git@github.com:work-org/docs.git")
	mine := clone(t, filepath.Join(personal, "my-notes"), "https://github.com/me/docs")

	d, f := find(t, dirs(work, personal), "me/docs")
	if d != mine || f.Path != personal {
		t.Fatalf("got %q in %q", d, f.Path)
	}
	if d, _ := find(t, dirs(work, personal), "Work-Org/Docs"); d != filepath.Join(work, "docs") {
		t.Fatalf("owner and name match case-insensitively: %q", d)
	}
}

func TestANameMatchNeedsAFolderWithoutRemotes(t *testing.T) {
	root := t.TempDir()
	clone(t, filepath.Join(root, "docs"), "https://github.com/work-org/docs")
	if _, _, err := Find(dirs(root), "me/docs"); err == nil || !strings.Contains(err.Error(), "no clone of me/docs in "+root) {
		t.Fatalf("a same-named clone of another repo must not be used: %v", err)
	}

	plain := filepath.Join(root, "group", "api")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Find(dirs(root), "acme/api"); err == nil {
		t.Fatal("a plain folder named after the repo is not a clone and is never used")
	}
	if repos, isClone := remotes(plain); repos != nil || isClone {
		t.Fatalf("a plain folder: %q %v", repos, isClone)
	}
	bare := clone(t, filepath.Join(root, "tool"))
	if d, _ := find(t, dirs(root), "acme/tool"); d != bare {
		t.Fatalf("a clone without remotes is matched by name: %q", d)
	}
}

func TestSearchOrder(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	clone(t, filepath.Join(second, "api"), "https://github.com/acme/api")
	nested := clone(t, filepath.Join(first, "z-org", "api"), "https://github.com/acme/api")
	if d, f := find(t, dirs(first, second), "acme/api"); d != nested || f.Path != first {
		t.Fatalf("the first folder wins: %q", d)
	}
	direct := clone(t, filepath.Join(first, "zz-api"), "https://github.com/acme/api")
	if d, _ := find(t, dirs(first, second), "acme/api"); d != direct {
		t.Fatalf("a folder's own children come before the level below: %q", d)
	}
	clone(t, first, "https://github.com/acme/api")
	if d, _ := find(t, dirs(first, second), "acme/api"); d != first {
		t.Fatalf("the folder itself comes first: %q", d)
	}
}

func TestEveryRemoteCounts(t *testing.T) {
	root := t.TempDir()
	fork := clone(t, filepath.Join(root, "tool"), "https://github.com/me/tool", "https://github.com/upstream-owner/tool")
	if d, _ := find(t, dirs(root), "upstream-owner/tool"); d != fork {
		t.Fatalf("a fork's clone serves the upstream repo's PRs too: %q", d)
	}
}

func TestWorktreeAndSubmodule(t *testing.T) {
	root := t.TempDir()
	main := clone(t, filepath.Join(root, "main-clone"), "https://github.com/acme/api")
	wtGit := filepath.Join(main, ".git", "worktrees", "feature")
	if err := os.MkdirAll(wtGit, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(wtGit, "commondir"), []byte("../..\n"), 0o644)
	wt := filepath.Join(root, "feature-wt")
	os.MkdirAll(wt, 0o755)
	os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+wtGit+"\n"), 0o644)

	sub := filepath.Join(root, "parent", "lib")
	os.MkdirAll(sub, 0o755)
	modGit := filepath.Join(root, "parent", ".git", "modules", "lib")
	os.MkdirAll(modGit, 0o755)
	os.WriteFile(filepath.Join(modGit, "config"), []byte("[remote \"origin\"]\n\turl = https://github.com/acme/lib\n"), 0o644)
	os.WriteFile(filepath.Join(sub, ".git"), []byte("gitdir: ../.git/modules/lib\n"), 0o644)

	if got, _ := remotes(wt); len(got) != 1 || got[0] != "acme/api" {
		t.Fatalf("a worktree reads its main repository's config: %q", got)
	}
	if got, _ := remotes(sub); len(got) != 1 || got[0] != "acme/lib" {
		t.Fatalf("a submodule reads its own git folder, relative to the clone: %q", got)
	}
	if d, _ := find(t, dirs(root), "acme/lib"); d != sub {
		t.Fatalf("submodule clone: %q", d)
	}
	absCommon := filepath.Join(root, "abs-wt")
	absGit := filepath.Join(root, "abs-gitdir")
	os.MkdirAll(absCommon, 0o755)
	os.MkdirAll(absGit, 0o755)
	os.WriteFile(filepath.Join(absGit, "commondir"), []byte(filepath.Join(main, ".git")), 0o644)
	os.WriteFile(filepath.Join(absCommon, ".git"), []byte("gitdir: "+absGit), 0o644)
	if got, _ := remotes(absCommon); len(got) != 1 || got[0] != "acme/api" {
		t.Fatalf("an absolute commondir works too: %q", got)
	}
}

func TestHiddenFoldersAndDepthAreNotSearched(t *testing.T) {
	root := t.TempDir()
	clone(t, filepath.Join(root, ".cache", "api"), "https://github.com/acme/api")
	clone(t, filepath.Join(root, "a", "b", "api"), "https://github.com/acme/api")
	if _, _, err := Find(dirs(root), "acme/api"); err == nil {
		t.Fatal("hidden folders and clones three levels down are not searched")
	}
	if _, _, err := Find(dirs(filepath.Join(root, "missing")), "acme/api"); err == nil {
		t.Fatal("a missing folder finds nothing")
	}
}
