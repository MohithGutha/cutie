// Package clones finds the local clone of a GitHub repo in the configured folders.
package clones

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rohansharmasitoula/cutie/internal/config"
)

// Find returns the clone of repo ("owner/name") and the folder it was found in.
//
// Each folder is searched in order: the folder itself, its folders, then one level
// below those. A clone whose git remotes include repo wins, the best ranked (see rank) if
// there are several, the first in search order on a tie. Failing that, a clone named
// after the repo is used only when it has no remotes at all. A plain folder (not a git
// clone) or a same-named clone of someone else's repo is never opened by mistake.
func Find(folders []config.Folder, repo string) (string, config.Folder, error) {
	want := strings.ToLower(repo)
	name := repo[strings.LastIndex(repo, "/")+1:]
	type candidate struct {
		dir     string
		folder  config.Folder
		isClone bool
		remotes []remote
	}
	var all []candidate
	for _, f := range folders {
		for _, dir := range candidates(f.Path) {
			found, isClone := remotes(dir)
			all = append(all, candidate{dir, f, isClone, found})
		}
	}
	var best candidate
	bestRank := -1
	for _, c := range all {
		if r := rank(c.dir, c.remotes, want, name); r > bestRank {
			best, bestRank = c, r
		}
	}
	if bestRank >= 0 {
		return best.dir, best.folder, nil
	}
	for _, c := range all {
		if filepath.Base(c.dir) == name && c.isClone && len(c.remotes) == 0 {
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

// rank scores the clone at dir as a clone of want, or -1 when no remote of it is want.
// Each rule outweighs all the ones after it: .git is a folder (a worktree or submodule
// has a file), origin is want, dir is named after the repo, a remote of want is on the
// host gh reads: $GH_HOST, or github.com when it is unset.
func rank(dir string, remotes []remote, want, name string) int {
	matched, origin, onHost := false, false, false
	ghHost := os.Getenv("GH_HOST")
	if ghHost == "" {
		ghHost = "github.com"
	}
	for _, r := range remotes {
		if r.repo != want {
			continue
		}
		matched = true
		origin = origin || r.name == "origin"
		onHost = onHost || strings.EqualFold(r.host, ghHost)
	}
	if !matched {
		return -1
	}
	info, err := os.Stat(filepath.Join(dir, ".git"))
	score := 0
	for _, ok := range []bool{err == nil && info.IsDir(), origin, strings.EqualFold(filepath.Base(dir), name), onHost} {
		score *= 2
		if ok {
			score++
		}
	}
	return score
}

// candidates is root, then its folders, then their folders, each level sorted. Hidden
// folders are skipped, and links to folders are followed.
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
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		isDir := e.IsDir()
		if e.Type()&fs.ModeSymlink != 0 {
			// A link back up the tree cannot recurse: candidates stops two levels down.
			info, err := os.Stat(path)
			isDir = err == nil && info.IsDir()
		}
		if isDir {
			out = append(out, path)
		}
	}
	return out
}

type remote struct {
	name string // as in [remote "name"]
	repo string // owner/name, lowercased
	host string
}

// remotes lists the remotes of the clone at dir whose URL RepoOf understands, and
// whether dir is a git clone at all.
func remotes(dir string) (found []remote, isClone bool) {
	f, err := os.Open(gitConfig(dir))
	if err != nil {
		return nil, false
	}
	defer f.Close()
	section := "" // the name of the [remote] section being read
	inRemote := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			section, inRemote = strings.CutPrefix(line, `[remote "`)
			section, _, _ = strings.Cut(section, `"`)
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if inRemote && ok && strings.TrimSpace(key) == "url" {
			url := strings.TrimSpace(value)
			if r := RepoOf(url); r != "" {
				found = append(found, remote{section, r, hostOf(url)})
			}
		}
	}
	return found, true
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

// hostOf is the host of a remote URL that RepoOf understands, without user or port.
func hostOf(url string) string {
	_, rest, hasScheme := strings.Cut(url, "://")
	if !hasScheme {
		rest = url
	}
	host, _, _ := strings.Cut(rest, "/")
	host = host[strings.LastIndex(host, "@")+1:]
	host, _, _ = strings.Cut(host, ":")
	return host
}
