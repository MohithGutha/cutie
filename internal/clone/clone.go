// Package clone clones a repo that has no local clone yet, with a coding agent, and
// only reports success once the clone is verified on disk. The agent's own "done" is
// never trusted: an LLM can stop early, fail quietly or claim success. Completion is
// the agent settling (idle, done or gone) AND an independent check of the target
// directory: it is a real git work tree, its origin is exactly the requested
// owner/repo, HEAD resolves and the work tree is clean (a half-finished checkout is
// not). The reviewer is started from Ensure's callback, which runs only after that.
package clone

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/utils"
)

// DefaultHost is the git host repos are cloned from.
const DefaultHost = "github.com"

var (
	ownerRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	nameRe  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	scpRe   = regexp.MustCompile(`^([A-Za-z0-9._-]+)@([^:/\s]+):([^/\s]+)/([^/\s]+?)(?:\.git)?/?$`)
)

// ParseRepo splits and validates "owner/repo". Anything that is not exactly a GitHub
// owner and repo name (extra segments, "..", a .git suffix, URLs) is rejected, so the
// result is safe in a path and as a command argument.
func ParseRepo(s string) (owner, name string, err error) {
	o, n, ok := strings.Cut(s, "/")
	if !ok || !ownerRe.MatchString(o) || !nameRe.MatchString(n) ||
		n == "." || n == ".." || strings.HasSuffix(strings.ToLower(n), ".git") || strings.HasPrefix(n, "-") {
		return "", "", fmt.Errorf("invalid repo %q: want owner/repo", s)
	}
	return o, n, nil
}

// Target is where owner/name is cloned: <root>/<owner>/<name>, one folder down like
// cutie's repo lookup expects, and unique per owner so two owners' same-named repos
// never share a directory. root must be an absolute, existing directory; the result is
// built on root with symlinks resolved, so it cannot escape it. Nothing is created and
// an existing target is an error: an existing directory is never reused or overwritten.
func Target(root, owner, name string) (dir string, err error) {
	if _, _, err := ParseRepo(owner + "/" + name); err != nil {
		return "", err
	}
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("clone root %q is not an absolute path", root)
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("clone root: %w", err)
	}
	if st, err := os.Stat(real); err != nil || !st.IsDir() {
		return "", fmt.Errorf("clone root %s is not a directory", root)
	}
	ownerDir := filepath.Join(real, owner)
	if st, err := os.Lstat(ownerDir); err == nil {
		if !st.IsDir() { // also rejects a symlink: it could point anywhere
			return "", fmt.Errorf("%s exists and is not a plain directory", ownerDir)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	dir = filepath.Join(ownerDir, name)
	if _, err := os.Lstat(dir); err == nil {
		return "", fmt.Errorf("%s already exists: not overwriting it", dir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return dir, nil
}

// Prompt is what the cloning agent is told. It carries no credentials: gh and git use
// the user's own configured auth.
func Prompt(owner, name, dir string) string {
	quotedDir := "'" + strings.ReplaceAll(dir, "'", "'\\''") + "'"
	return fmt.Sprintf(`Clone the GitHub repository %[1]s/%[2]s into exactly this directory: %[3]s

Run: gh repo clone %[1]s/%[2]s %[4]s

Rules:
- The directory must not exist yet; if it does, stop and say so. Never delete or overwrite anything.
- Clone only that repo, only to that path. Do not cd elsewhere, check out other branches, install, build, or edit files.
- Never put tokens or passwords in URLs, commands or output. Use the existing gh/git login only.
- If the clone fails (auth, not found, network), report the error and stop. Do not retry with other credentials or another repo.
- When the clone has finished, stop. Do not do anything else.`, owner, name, dir, quotedDir)
}

// Remote is a parsed origin URL.
type Remote struct{ Host, Owner, Name string }

// ParseRemote parses an https, ssh:// or scp-style (git@host:owner/repo) GitHub-style
// remote. A URL with embedded credentials is an error (its text is not echoed); the
// only user accepted is "git" over ssh.
func ParseRemote(raw string) (Remote, error) {
	raw = strings.TrimSpace(raw)
	if m := scpRe.FindStringSubmatch(raw); m != nil {
		if m[1] != "git" {
			return Remote{}, errors.New("origin has an unexpected ssh user")
		}
		return Remote{Host: strings.ToLower(m[2]), Owner: m[3], Name: m[4]}, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return Remote{}, errors.New("origin is not a recognizable git URL")
	}
	switch u.Scheme {
	case "https":
		if u.User != nil {
			return Remote{}, errors.New("origin URL embeds credentials: refusing it")
		}
	case "ssh":
		if u.User == nil || u.User.Username() != "git" {
			return Remote{}, errors.New("origin has an unexpected ssh user")
		}
		if _, has := u.User.Password(); has {
			return Remote{}, errors.New("origin URL embeds credentials: refusing it")
		}
	default:
		return Remote{}, fmt.Errorf("origin uses unsupported scheme %q", u.Scheme)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return Remote{}, errors.New("origin URL has a query or fragment")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 {
		return Remote{}, errors.New("origin path is not owner/repo")
	}
	return Remote{Host: strings.ToLower(u.Hostname()), Owner: parts[0], Name: strings.TrimSuffix(parts[1], ".git")}, nil
}

// HasRemote reports whether any remote of the clone in dir is owner/name. It only finds
// clones that already exist, so unlike Verify it accepts SSH host aliases and forks that
// keep the original repo as a second remote.
func HasRemote(git Git, dir, owner, name string) bool {
	out, err := git(dir, "config", "--get-regexp", `^remote\..*\.url$`)
	if err != nil {
		return false
	}
	want := strings.ToLower(owner + "/" + name)
	for _, line := range strings.Split(out, "\n") {
		_, raw, _ := strings.Cut(line, " ")
		u := strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), "/"), ".git")
		if strings.HasSuffix(u, "/"+want) || strings.HasSuffix(u, ":"+want) {
			return true
		}
	}
	return false
}

var (
	userinfoRe = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)[^/\s@]+@`)
	tokenRe    = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})\b`)
)

// Redact removes URL credentials and GitHub tokens from text before it is logged or
// shown.
func Redact(s string) string {
	return tokenRe.ReplaceAllString(userinfoRe.ReplaceAllString(s, "${1}***@"), "***")
}

// Git runs git with args in dir and returns trimmed stdout.
type Git func(dir string, args ...string) (string, error)

// ExecGit is the real Git. Failures are redacted.
func ExecGit(dir string, args ...string) (string, error) {
	out, err := utils.Run("git", append([]string{"-C", dir}, args...)...)
	if err != nil {
		return "", errors.New(Redact(err.Error()))
	}
	return strings.TrimSpace(string(out)), nil
}

// Verify checks that dir is a complete, plain clone of host/owner/name. It never
// touches the network and never writes.
func Verify(git Git, host, owner, name, dir string) error {
	st, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("clone not there yet: %w", err)
	}
	if !st.IsDir() { // a symlink could point at some other repo
		return fmt.Errorf("%s is not a plain directory", dir)
	}
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil {
		return errors.New("no .git in the target: not a clone (yet)")
	}
	top, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return fmt.Errorf("not a git work tree: %w", err)
	}
	if !samePath(top, dir) {
		return fmt.Errorf("git work tree is %s, not the target", top)
	}
	raw, err := git(dir, "config", "--get", "remote.origin.url")
	if err != nil {
		return errors.New("clone has no origin remote")
	}
	r, err := ParseRemote(raw)
	if err != nil {
		return err
	}
	if r.Host != strings.ToLower(host) || !strings.EqualFold(r.Owner, owner) || !strings.EqualFold(r.Name, name) {
		return fmt.Errorf("origin is %s/%s/%s, want %s/%s/%s", r.Host, r.Owner, r.Name, host, owner, name)
	}
	if _, err := git(dir, "rev-parse", "--verify", "HEAD^{commit}"); err != nil {
		return errors.New("HEAD does not resolve to a commit: clone is empty or unfinished")
	}
	if status, err := git(dir, "status", "--porcelain"); err != nil {
		return fmt.Errorf("git status: %w", err)
	} else if status != "" {
		return errors.New("work tree is not clean: checkout is unfinished or was modified")
	}
	return nil
}

func samePath(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}

// Runner is the agent side: herdr in production, a fake in tests.
type Runner interface {
	// StartAgent starts a named agent in a pane whose cwd is dir and sends it prompt.
	// It returns the pane ID.
	StartAgent(ctx context.Context, name, dir, prompt string) (pane string, err error)
	// AgentStatus is the named agent's status ("working", "blocked", "idle", "done"),
	// found=false when no such agent is live.
	AgentStatus(name string) (status string, found bool, err error)
	// Close closes the pane.
	Close(pane string) error
}

// Workflow clones a missing repo with an agent, then hands the verified directory on.
type Workflow struct {
	Runner Runner
	// Git defaults to ExecGit, Host to DefaultHost.
	Git  Git
	Host string
	// Poll (default 2s) is the check interval; Grace (default 45s) is how long a
	// settled agent may take to show a valid clone; Timeout (default 10m) bounds it all.
	Poll, Grace, Timeout time.Duration
	// Now and Sleep default to the real clock; tests replace them.
	Now   func() time.Time
	Sleep func(context.Context, time.Duration) error
}

func (w Workflow) withDefaults() Workflow {
	if w.Git == nil {
		w.Git = ExecGit
	}
	if w.Host == "" {
		w.Host = DefaultHost
	}
	if w.Poll <= 0 {
		w.Poll = 2 * time.Second
	}
	if w.Grace <= 0 {
		w.Grace = 45 * time.Second
	}
	if w.Timeout <= 0 {
		w.Timeout = 10 * time.Minute
	}
	if w.Now == nil {
		w.Now = time.Now
	}
	if w.Sleep == nil {
		w.Sleep = func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		}
	}
	return w
}

// AgentName is a herdr-valid agent name for cloning repo, e.g. "cln-api".
func AgentName(repoName string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(repoName) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	s := "cln-" + b.String()
	if len(s) > 32 {
		s = s[:32]
	}
	return s
}

// Clone has the agent clone owner/name under root and returns the verified directory.
// It fails, leaving whatever is on disk alone, if the target already exists, if the
// agent does not settle before Timeout, or if the settled result does not verify.
func (w Workflow) Clone(ctx context.Context, root, repo string) (string, error) {
	w = w.withDefaults()
	owner, name, err := ParseRepo(repo)
	if err != nil {
		return "", err
	}
	dir, err := Target(root, owner, name)
	if err != nil {
		return "", err
	}
	ownerDir := filepath.Dir(dir)
	if err := os.Mkdir(ownerDir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	agent := AgentName(name)
	if live, found, err := w.Runner.AgentStatus(agent); err != nil {
		return "", err
	} else if found {
		return "", fmt.Errorf("agent %s is already running (%s): not starting a second clone", agent, live)
	}
	pane, err := w.Runner.StartAgent(ctx, agent, ownerDir, Prompt(owner, name, dir))
	if err != nil {
		return "", fmt.Errorf("starting clone agent: %s", Redact(err.Error()))
	}
	if err := w.await(ctx, agent, owner, name, dir); err != nil {
		return "", err // the pane stays open: its output explains a failure
	}
	_ = w.Runner.Close(pane)
	return dir, nil
}

func (w Workflow) await(ctx context.Context, agent, owner, name, dir string) error {
	start := w.Now()
	var settledSince time.Time
	seen := false
	for {
		status, found, err := w.Runner.AgentStatus(agent)
		if err != nil {
			return err
		}
		settled := false
		switch {
		case found && (status == "idle" || status == "done"):
			settled, seen = true, true
		case found:
			seen = true // working or blocked
		default:
			settled = seen // it was live and is gone; never seen yet means not up yet
		}
		verr := Verify(w.Git, w.Host, owner, name, dir)
		if settled && verr == nil {
			return nil
		}
		now := w.Now()
		if settled {
			if settledSince.IsZero() {
				settledSince = now
			}
			if now.Sub(settledSince) >= w.Grace {
				return fmt.Errorf("clone agent finished but the clone is not valid: %s", Redact(verr.Error()))
			}
		} else {
			settledSince = time.Time{}
		}
		if now.Sub(start) >= w.Timeout {
			msg := "timed out waiting for the clone"
			if status == "blocked" {
				msg += " (agent is blocked waiting for you)"
			}
			if verr != nil {
				msg += ": " + Redact(verr.Error())
			}
			return errors.New(msg)
		}
		if err := w.Sleep(ctx, w.Poll); err != nil {
			return err
		}
	}
}

// Ensure clones repo under root unless a clone already exists in dir (the caller's own
// lookup result, "" if none), then calls start with the directory to work in. start is
// the reviewer launch and runs only after a clone was verified; any failure returns
// before it. A caller-supplied existing dir is verified as the right repo too, so a
// same-named folder of another repo is never reviewed as this one.
func (w Workflow) Ensure(ctx context.Context, root, repo, existing string, start func(dir string) error) error {
	w = w.withDefaults()
	owner, name, err := ParseRepo(repo)
	if err != nil {
		return err
	}
	dir := existing
	if dir != "" {
		if err := Verify(w.Git, w.Host, owner, name, dir); err != nil {
			return fmt.Errorf("existing %s is not a usable clone of %s: %s", dir, repo, Redact(err.Error()))
		}
	} else if dir, err = w.Clone(ctx, root, repo); err != nil {
		return err
	}
	return start(dir)
}
