package clones

import (
	"maps"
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

func repos(dir string) (out []string) {
	found, _ := remotes(dir)
	for _, r := range found {
		out = append(out, r.repo)
	}
	return out
}

// clone makes dir a git clone with the given remote URLs (none: a clone without remotes).
// The first remote is origin.
func clone(t *testing.T, dir string, urls ...string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "[core]\n\tbare = false\n[branch \"main\"]\n\tremote = origin\n"
	for i, u := range urls {
		name := "origin"
		if i > 0 {
			name = "r" + string(rune('0'+i))
		}
		cfg += "[remote \"" + name + "\"]\n\turl = " + u + "\n\tfetch = +refs/heads/*:refs/remotes/r/*\n"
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

func TestARemoteMatchInALaterFolderBeatsAFolderName(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	clone(t, filepath.Join(first, "api"))
	match := clone(t, filepath.Join(second, "service"), "https://github.com/acme/api")
	if d, f := find(t, dirs(first, second), "acme/api"); d != match || f.Path != second {
		t.Fatalf("got %q in %q", d, f.Path)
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
	if found, isClone := remotes(plain); found != nil || isClone {
		t.Fatalf("a plain folder: %v %v", found, isClone)
	}
	bare := clone(t, filepath.Join(root, "tool"))
	if d, _ := find(t, dirs(root), "acme/tool"); d != bare {
		t.Fatalf("a clone without remotes is matched by name: %q", d)
	}
}

// A task's repo is a folder name: the first clone of that name, whatever its remotes; a
// plain folder of that name is not a clone.
func TestAFolderNameFindsTheFirstCloneOfThatName(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(first, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	nested := clone(t, filepath.Join(first, "acme", "api"), "https://github.com/acme/api")
	clone(t, filepath.Join(second, "api"))
	if d, f := find(t, dirs(first, second), "api"); d != nested || f.Path != first {
		t.Fatalf("got %q in %q", d, f.Path)
	}
	if _, _, err := Find(dirs(first, second), "web"); err == nil {
		t.Fatal("no folder of that name, no clone")
	}
}

// Every clone here ranks the same, so only the search order decides.
func TestSearchOrder(t *testing.T) {
	first, second := filepath.Join(t.TempDir(), "api"), t.TempDir()
	clone(t, filepath.Join(second, "api"), "https://github.com/acme/api")
	nested := clone(t, filepath.Join(first, "z-org", "api"), "https://github.com/acme/api")
	if d, f := find(t, dirs(first, second), "acme/api"); d != nested || f.Path != first {
		t.Fatalf("the first folder wins: %q", d)
	}
	direct := clone(t, filepath.Join(first, "api"), "https://github.com/acme/api")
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

	if got := repos(wt); len(got) != 1 || got[0] != "acme/api" {
		t.Fatalf("a worktree reads its main repository's config: %q", got)
	}
	if got := repos(sub); len(got) != 1 || got[0] != "acme/lib" {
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
	if got := repos(absCommon); len(got) != 1 || got[0] != "acme/api" {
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

// worktree makes dir a linked worktree of the clone at main.
func worktree(t *testing.T, main, dir string) {
	t.Helper()
	gitDir := filepath.Join(main, ".git", "worktrees", filepath.Base(dir))
	for _, d := range []string{gitDir, dir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(gitDir, "commondir"), []byte("../..\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: "+gitDir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTheMainCloneWinsOverAWorktreeForkOrMirror(t *testing.T) {
	t.Setenv("GH_HOST", "")
	t.Run("worktree", func(t *testing.T) {
		root := t.TempDir()
		main := clone(t, filepath.Join(root, "app"), "https://github.com/acme/app")
		worktree(t, main, filepath.Join(root, "aaa-fix"))
		if d, _ := find(t, dirs(root), "acme/app"); d != main {
			t.Fatalf("got %q", d)
		}
	})
	t.Run("fork", func(t *testing.T) {
		root := t.TempDir()
		clone(t, filepath.Join(root, "aaa-myfork"), "git@github.com:me/lib.git", "git@github.com:acme/lib.git")
		main := clone(t, filepath.Join(root, "lib"), "git@github.com:acme/lib.git")
		if d, _ := find(t, dirs(root), "acme/lib"); d != main {
			t.Fatalf("got %q", d)
		}
	})
	t.Run("mirror", func(t *testing.T) {
		root := t.TempDir()
		clone(t, filepath.Join(root, "a-gitlab-mirror"), "https://gitlab.com/acme/api")
		main := clone(t, filepath.Join(root, "api"), "https://github.com/acme/api")
		if d, _ := find(t, dirs(root), "acme/api"); d != main {
			t.Fatalf("got %q", d)
		}
	})
}

// Each case has two clones of acme/api. "better" wins on one rule although "other",
// which sorts first, wins on every rule below it.
func TestRankingOfRemoteMatches(t *testing.T) {
	const (
		hub    = "https://github.com/acme/api"
		mirror = "https://gitlab.com/acme/api"
		own    = "https://github.com/me/api"
	)
	t.Run("a .git folder beats origin, name and host", func(t *testing.T) {
		t.Setenv("GH_HOST", "")
		root := t.TempDir()
		main := clone(t, filepath.Join(t.TempDir(), "main"), hub)
		worktree(t, main, filepath.Join(root, "a", "api"))
		better := clone(t, filepath.Join(root, "b", "kept"), own, mirror)
		if d, _ := find(t, dirs(root), "acme/api"); d != better {
			t.Fatalf("got %q", d)
		}
	})
	cases := []struct {
		rule                  string
		otherDir, betterDir   string
		otherURLs, betterURLs []string
	}{
		{"origin beats name and host", "a/api", "b/kept", []string{own, hub}, []string{mirror, mirror}},
		{"name beats host", "a/copy", "b/API", []string{hub}, []string{mirror}},
		{"github.com beats another host", "a/api", "b/api", []string{mirror}, []string{hub}},
		{"an scp remote on github.com counts", "a/api", "b/api", []string{"git@gitlab.com:acme/api"}, []string{"git@GitHub.com:acme/api"}},
		{"any matching remote's host counts", "a/api", "b/api", []string{mirror}, []string{mirror, "ssh://git@github.com:22/acme/api", mirror}},
	}
	for _, c := range cases {
		t.Run(c.rule, func(t *testing.T) {
			t.Setenv("GH_HOST", "")
			root := t.TempDir()
			clone(t, filepath.Join(root, c.otherDir), c.otherURLs...)
			better := clone(t, filepath.Join(root, c.betterDir), c.betterURLs...)
			if d, _ := find(t, dirs(root), "acme/api"); d != better {
				t.Fatalf("got %q", d)
			}
		})
	}
	t.Run("GH_HOST counts like github.com", func(t *testing.T) {
		t.Setenv("GH_HOST", "ghe.example.com")
		root := t.TempDir()
		clone(t, filepath.Join(root, "a", "api"), mirror)
		better := clone(t, filepath.Join(root, "b", "api"), "https://user@ghe.example.com/acme/api")
		if d, _ := find(t, dirs(root), "acme/api"); d != better {
			t.Fatalf("got %q", d)
		}
	})
	// gh reads only GH_HOST when it is set, so a github.com clone is another repo's.
	t.Run("GH_HOST replaces github.com", func(t *testing.T) {
		t.Setenv("GH_HOST", "ghe.example.com")
		root := t.TempDir()
		clone(t, filepath.Join(root, "a", "api"), hub)
		better := clone(t, filepath.Join(root, "b", "api"), "git@ghe.example.com:acme/api")
		if d, _ := find(t, dirs(root), "acme/api"); d != better {
			t.Fatalf("got %q", d)
		}
	})
	t.Run("a remote with no host is on no host", func(t *testing.T) {
		t.Setenv("GH_HOST", "")
		root := t.TempDir()
		clone(t, filepath.Join(root, "a", "api"), "file:///srv/mirror/acme/api.git")
		better := clone(t, filepath.Join(root, "b", "api"), hub)
		if d, _ := find(t, dirs(root), "acme/api"); d != better {
			t.Fatalf("got %q", d)
		}
	})
}

func TestSymlinkedClonesAndOrgFoldersAreFound(t *testing.T) {
	root, elsewhere := t.TempDir(), t.TempDir()
	clone(t, filepath.Join(elsewhere, "s"), "https://github.com/acme/s")
	clone(t, filepath.Join(elsewhere, "org", "api"), "https://github.com/acme/api")
	link := func(target, name string) {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	link(filepath.Join(elsewhere, "s"), "s")
	link(filepath.Join(elsewhere, "org"), "acme")
	link(filepath.Join(elsewhere, "gone"), "dangling")
	link(filepath.Join(elsewhere, "s"), ".hidden")

	for repo, want := range map[string]string{"acme/s": "s", "acme/api": filepath.Join("acme", "api")} {
		if d, _ := find(t, dirs(root), repo); d != filepath.Join(root, want) {
			t.Errorf("%s: got %q", repo, d)
		}
	}
	if got := subdirs(root); len(got) != 2 {
		t.Fatalf("a dangling or hidden link is not a folder to search: %q", got)
	}
}

// gitConfigAt makes dir a clone whose .git/config is cfg.
func gitConfigAt(t *testing.T, dir, cfg string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "config"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func listed(t *testing.T, folders ...string) map[string]string {
	t.Helper()
	got := map[string]string{}
	for _, c := range List(dirs(folders...)) {
		got[filepath.Base(c.Dir)] = c.Repo
	}
	return got
}

// A clone alone in its folder is named by its best remote, as its URL spells it: the
// one gh repo set-default marked, then upstream, github, origin, then the first.
func TestListNamesAClonesByItsBestRemote(t *testing.T) {
	for want, cfg := range map[string]string{
		"Acme/API": "[remote \"origin\"]\n\turl = git@github.com:Acme/API.git\n",
		"me/api":   "[remote \"mine\"]\n\turl = https://github.com/me/api\n[remote \"other\"]\n\turl = https://github.com/you/api\n",
		"acme/api": "[remote \"origin\"]\n\turl = https://github.com/me/api\n[remote \"UPSTREAM\"]\n\turl = https://github.com/acme/api\n[remote \"github\"]\n\turl = https://github.com/gh/api\n",
		"gh/api":   "[remote \"origin\"]\n\turl = https://github.com/me/api\n[remote \"github\"]\n\turl = https://github.com/gh/api\n[remote \"x\"]\n\turl = https://github.com/x/api\n",
		"me/fork":  "[remote \"x\"]\n\turl = https://github.com/x/fork\n[remote \"origin\"]\n\turl = https://github.com/me/fork\n",
		"me/pick":  "[remote \"upstream\"]\n\turl = https://github.com/acme/pick\n[remote \"origin\"]\n\tgh-resolved = base\n\turl = https://github.com/me/pick\n",
		"loose":    "[remote \"origin\"]\n\turl = /local/path\n",
	} {
		root := t.TempDir()
		name := want[strings.Index(want, "/")+1:]
		gitConfigAt(t, filepath.Join(root, strings.ToLower(name)), cfg)
		if got := listed(t, root)[strings.ToLower(name)]; got != want {
			t.Errorf("named %q, want %q, for:\n%s", got, want, cfg)
		}
	}
}

// A remote names a clone only when it leads Find back to that clone, so a clone is never
// named after another clone's repo: its folder name stands in, or nothing when that too
// leads elsewhere. Every clone is listed once, plain folders not at all.
func TestListNamesEachCloneByWhatOpensIt(t *testing.T) {
	root, later := t.TempDir(), t.TempDir()
	clone(t, filepath.Join(root, "lib"), "https://github.com/acme/lib")
	gitConfigAt(t, filepath.Join(root, "lib-extras"), // a fork of lib kept beside it
		"[remote \"origin\"]\n\turl = https://github.com/acme/lib-extras\n[remote \"upstream\"]\n\turl = https://github.com/acme/lib\n")
	worktree(t, filepath.Join(root, "lib"), filepath.Join(root, "lib-task"))
	clone(t, filepath.Join(root, "copy"), "https://github.com/acme/lib") // a second clone of lib
	gitConfigAt(t, filepath.Join(root, "scratch"), "")                   // no remotes
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	clone(t, filepath.Join(later, "lib"), "https://github.com/acme/lib") // lib again, later on
	want := map[string]string{"lib": "acme/lib", "lib-extras": "acme/lib-extras", "lib-task": "lib-task", "copy": "copy", "scratch": "scratch"}
	all := List(dirs(root, later, root)) // a folder listed twice is searched once
	got := map[string]string{}
	for _, c := range all {
		if c.Dir == filepath.Join(later, "lib") {
			if c.Repo != "" {
				t.Errorf("the later lib is reached by %q, but Find opens the first", c.Repo)
			}
			continue
		}
		got[filepath.Base(c.Dir)] = c.Repo
	}
	if len(all) != 6 || !maps.Equal(got, want) {
		t.Fatalf("listed %d: %v, want %v", len(all), got, want)
	}
	for name, repo := range want { // each name opens its own clone
		if dir, _ := find(t, dirs(root, later), repo); filepath.Base(dir) != name || filepath.Dir(dir) != root {
			t.Errorf("Find(%q) = %q, want %s", repo, dir, name)
		}
	}
}

// GitHub names ignore case, so a remote written Acme/API is a clone of acme/api.
func TestARemoteMatchIgnoresCase(t *testing.T) {
	root := t.TempDir()
	want := clone(t, filepath.Join(root, "x"), "https://github.com/Acme/API.git")
	for _, repo := range []string{"acme/api", "ACME/Api"} {
		if got, _ := find(t, dirs(root), repo); got != want {
			t.Errorf("Find(%q) = %q, want %q", repo, got, want)
		}
	}
}
