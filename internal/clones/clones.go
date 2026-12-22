// Package clones finds the local clone of a GitHub repo in the configured folders.
package clones

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/rohansharmasitoula/cutie/internal/config"
)

// Find returns the clone of repo ("owner/name") and the folder it was found in. A repo
// without an owner is a folder name, as a task's repo is (CUTIE_REPO_MAP or the picker):
// the first clone in search order in a folder of that name, whatever its remotes.
//
// Each folder is searched in order: the folder itself, its folders, then one level
// below those. A clone whose git remotes include repo wins, the best ranked (see rank) if
// there are several, the first in search order on a tie. Failing that, a clone named
// after the repo is used only when it has no remotes at all. A plain folder (not a git
// clone) or a same-named clone of someone else's repo is never opened by mistake.
func Find(folders []config.Folder, repo string) (string, config.Folder, error) {
	if c, ok := lookup(scan(folders), repo); ok {
		return c.dir, c.folder, nil
	}
	paths := make([]string, len(folders))
	for i, f := range folders {
		paths[i] = f.Path
	}
	return "", config.Folder{}, fmt.Errorf("no clone of %s in %s or the folders below (add its folder to [[folders]] in config.toml, or set CUTIE_ROOT)",
		repo, strings.Join(paths, ", "))
}

// candidate is a folder Find may open, with its remotes when it is a clone.
type candidate struct {
	dir     string
	folder  config.Folder
	isClone bool
	remotes []remote
}

// scan reads every folder Find searches, in search order.
func scan(folders []config.Folder) []candidate {
	var all []candidate
	for _, f := range folders {
		for _, dir := range candidates(f.Path) {
			found, isClone := remotes(dir)
			all = append(all, candidate{dir, f, isClone, found})
		}
	}
	return all
}

// lookup is Find over the folders scan read.
func lookup(all []candidate, repo string) (candidate, bool) {
	want := strings.ToLower(repo)
	name := repo[strings.LastIndex(repo, "/")+1:]
	if !strings.Contains(repo, "/") {
		for _, c := range all {
			if c.isClone && filepath.Base(c.dir) == repo {
				return c, true
			}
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
		return best, true
	}
	for _, c := range all {
		if filepath.Base(c.dir) == name && c.isClone && len(c.remotes) == 0 {
			return c, true
		}
	}
	return candidate{}, false
}

// Clone is a clone in the configured folders, and Repo, the name Find opens it by.
type Clone struct {
	Dir  string
	Repo string
}

// List is every clone in the folders, once each, in search order, with the name Find
// opens it by: the first of its remotes' owner/names that leads Find to this clone, in
// the order the one `gh repo set-default` marked, upstream, github, origin, then the
// rest as listed; else its folder name, if that leads to it. Repo is "" for a clone no
// name reaches, such as a second clone of a repo whose folder name an earlier clone has.
func List(folders []config.Folder) []Clone {
	all := scan(folders)
	seen := map[string]bool{}
	var out []Clone
	for _, c := range all {
		if !c.isClone || seen[c.dir] {
			continue
		}
		seen[c.dir] = true
		e := Clone{Dir: c.dir}
		for _, name := range append(byPreference(c.remotes), filepath.Base(c.dir)) {
			if got, ok := lookup(all, name); ok && got.dir == c.dir {
				e.Repo = name
				break
			}
		}
		out = append(out, e)
	}
	return out
}

// byPreference is the remotes' owner/names as their URLs write them, in List's order.
func byPreference(remotes []remote) []string {
	score := func(r remote) int {
		if r.base {
			return 4
		}
		return map[string]int{"upstream": 3, "github": 2, "origin": 1}[strings.ToLower(r.name)]
	}
	rs := slices.Clone(remotes)
	slices.SortStableFunc(rs, func(a, b remote) int { return score(b) - score(a) })
	names := make([]string, len(rs))
	for i, r := range rs {
		names[i] = r.written
	}
	return names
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
	name    string // as in [remote "name"]
	repo    string // owner/name, lowercased
	written string // owner/name as the URL writes it
	host    string
	base    bool // `gh repo set-default` chose it: gh-resolved = base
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
	base := map[string]bool{} // the remotes marked gh-resolved = base
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			section, inRemote = strings.CutPrefix(line, `[remote "`)
			section, _, _ = strings.Cut(section, `"`)
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch {
		case !inRemote || !ok:
		case key == "url":
			if r := repoIn(value); r != "" {
				found = append(found, remote{name: section, repo: strings.ToLower(r), written: r, host: hostOf(value)})
			}
		case key == "gh-resolved":
			base[section] = value == "base"
		}
	}
	for i := range found {
		found[i].base = base[found[i].name]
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
func RepoOf(url string) string { return strings.ToLower(repoIn(url)) }

// repoIn is the owner/name a remote URL points at as the URL writes it, or "" (see RepoOf).
func repoIn(url string) string {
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
	return parts[len(parts)-2] + "/" + parts[len(parts)-1]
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
