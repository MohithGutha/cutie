// Package clones finds the local clone of a GitHub repo in the configured folders.
package clones

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rohansharmasitoula/cutie/internal/config"
)

// Find returns the clone of repo ("owner/name") and the folder it was found in.
//
// Each folder is searched in order: the folder itself, its folders, then one level
// below those. A clone whose git remotes include repo wins. Failing that, a clone named
// after the repo is used only when it has no remotes at all. A plain folder (not a git
// clone) or a same-named clone of someone else's repo is never opened by mistake.
func Find(folders []config.Folder, repo string) (string, config.Folder, error) {
	want := strings.ToLower(repo)
	name := repo[strings.LastIndex(repo, "/")+1:]
	type candidate struct {
		dir     string
		folder  config.Folder
		isClone bool
		repos   []string // owner/name of every remote, lowercased
	}
	var all []candidate
	for _, f := range folders {
		for _, dir := range candidates(f.Path) {
			repos, isClone := remotes(dir)
			all = append(all, candidate{dir, f, isClone, repos})
		}
	}
	for _, c := range all {
		for _, r := range c.repos {
			if r == want {
				return c.dir, c.folder, nil
			}
		}
	}
	for _, c := range all {
		if filepath.Base(c.dir) == name && c.isClone && len(c.repos) == 0 {
			return c.dir, c.folder, nil
		}
	}
	paths := make([]string, len(folders))
	for i, f := range folders {
		paths[i] = f.Path
	}
	return "", config.Folder{}, fmt.Errorf("no clone of %s in %s or the folders below (add its folder to [[folders]] in config.toml, or set CUTIE_ROOT)",
		repo, strings.Join(paths, ", "))
}

// candidates is root, then its folders, then their folders, each level sorted. Hidden
// folders are skipped.
func candidates(root string) []string {
	out := []string{root}
	level := []string{root}
	for range 2 {
		var next []string
		for _, dir := range level {
			next = append(next, subdirs(dir)...)
		}
		sort.Strings(next)
		out = append(out, next...)
		level = next
	}
	return out
}

func subdirs(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// remotes lists the owner/name of every remote of the clone at dir, lowercased, and
// whether dir is a git clone at all.
func remotes(dir string) (repos []string, isClone bool) {
	f, err := os.Open(gitConfig(dir))
	if err != nil {
		return nil, false
	}
	defer f.Close()
	inRemote := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			inRemote = strings.HasPrefix(line, `[remote "`)
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if inRemote && ok && strings.TrimSpace(key) == "url" {
			if r := RepoOf(strings.TrimSpace(value)); r != "" {
				repos = append(repos, r)
			}
		}
	}
	return repos, true
}

// gitConfig is the config file of the clone at dir. In a worktree or submodule .git
// is a file pointing at the real git folder; a worktree's config lives in the main
// repository, named by that folder's commondir file.
func gitConfig(dir string) string {
	gitDir := filepath.Join(dir, ".git")
	if b, err := os.ReadFile(gitDir); err == nil {
		target := strings.TrimSpace(strings.TrimPrefix(string(b), "gitdir:"))
		if !filepath.IsAbs(target) {
			target = filepath.Join(dir, target)
		}
		gitDir = target
		if common, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil {
			c := strings.TrimSpace(string(common))
			if !filepath.IsAbs(c) {
				c = filepath.Join(gitDir, c)
			}
			gitDir = c
		}
	}
	return filepath.Join(gitDir, "config")
}

// RepoOf is the lowercased owner/name a remote URL points at, or "" for a URL it does
// not understand. It reads https, ssh and scp-style ("git@host:owner/name") URLs.
func RepoOf(url string) string {
	path := url
	if i := strings.Index(url, "://"); i >= 0 {
		rest := url[i+3:]
		slash := strings.Index(rest, "/")
		if slash < 0 {
			return ""
		}
		path = rest[slash+1:]
	} else if at := strings.Index(url, ":"); at >= 0 {
		path = url[at+1:]
	} else {
		return ""
	}
	path = strings.TrimSuffix(strings.TrimSuffix(path, "/"), ".git")
	parts := strings.Split(path, "/")
	if len(parts) < 2 || parts[len(parts)-2] == "" || parts[len(parts)-1] == "" {
		return ""
	}
	return strings.ToLower(parts[len(parts)-2] + "/" + parts[len(parts)-1])
}
