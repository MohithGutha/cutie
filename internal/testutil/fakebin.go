// Package testutil holds helpers shared by cutie's tests. It is imported by _test.go
// files only.
package testutil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Rule is one canned answer of a fake command: the first rule whose Match occurs in
// the command's arguments (joined by spaces) answers. An empty Match matches anything.
// A Once rule answers only the first call it matches; later calls fall through to the
// rules after it, so a fake can answer the same command differently over time.
type Rule struct {
	Match  string
	Stdout string
	Stderr string
	Exit   int
	Once   bool
}

// Fake is a stand-in executable on PATH that records every call and answers from rules.
type Fake struct {
	t    testing.TB
	name string
	dir  string // holds the rules and the call log
}

// script answers from the rule files next to it and logs each call's arguments:
// \037 after every argument, \036 after every call, so arguments may hold newlines.
const script = `#!/bin/sh
d="$(cd "$(dirname "$0")" && pwd)/.fake-%[1]s"
for a in "$@"; do printf '%%s\037' "$a"; done >> "$d/log"
printf '\036' >> "$d/log"
i=0
while [ -f "$d/pat$i" ]; do
  if [ ! -f "$d/used$i" ] && printf '%%s\n' "$*" | grep -qF -e "$(cat "$d/pat$i")"; then
    if [ -f "$d/once$i" ]; then : > "$d/used$i"; fi
    cat "$d/out$i"
    cat "$d/err$i" >&2
    exit "$(cat "$d/code$i")"
  fi
  i=$((i+1))
done
echo "fake %[1]s: no rule for: $*" >&2
exit 97
`

// BinDir is a fresh folder put first on PATH, followed by the system folders the fake
// scripts need. Real gh, herdr and omp (in /opt/homebrew/bin, ~/.local/bin, …) are not
// reachable from a test that uses it.
func BinDir(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
	return dir
}

// NewFake installs a fake `name` in binDir answering from rules.
func NewFake(t testing.TB, binDir, name string, rules ...Rule) *Fake {
	t.Helper()
	f := &Fake{t: t, name: name, dir: filepath.Join(binDir, ".fake-"+name)}
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, name), []byte(fmt.Sprintf(script, name)), 0o755); err != nil {
		t.Fatal(err)
	}
	f.SetRules(rules...)
	return f
}

// SetRules replaces the fake's rules; calls logged so far are kept.
func (f *Fake) SetRules(rules ...Rule) {
	f.t.Helper()
	for _, pattern := range []string{"pat*", "once*", "used*"} {
		old, _ := filepath.Glob(filepath.Join(f.dir, pattern))
		for _, p := range old {
			os.Remove(p)
		}
	}
	for i, r := range rules {
		for ext, body := range map[string]string{"pat": r.Match, "out": r.Stdout, "err": r.Stderr, "code": fmt.Sprint(r.Exit)} {
			if err := os.WriteFile(filepath.Join(f.dir, fmt.Sprintf("%s%d", ext, i)), []byte(body), 0o644); err != nil {
				f.t.Fatal(err)
			}
		}
		if r.Once {
			if err := os.WriteFile(filepath.Join(f.dir, fmt.Sprintf("once%d", i)), nil, 0o644); err != nil {
				f.t.Fatal(err)
			}
		}
	}
}

// Calls returns the arguments of every call so far, oldest first.
func (f *Fake) Calls() [][]string {
	f.t.Helper()
	b, err := os.ReadFile(filepath.Join(f.dir, "log"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		f.t.Fatal(err)
	}
	var calls [][]string
	for _, rec := range strings.Split(strings.TrimSuffix(string(b), "\036"), "\036") {
		if rec == "" && len(b) == 0 {
			continue
		}
		args := strings.Split(strings.TrimSuffix(rec, "\037"), "\037")
		if len(args) == 1 && args[0] == "" {
			args = nil
		}
		calls = append(calls, args)
	}
	return calls
}

// CallsWith returns the calls whose joined arguments contain s.
func (f *Fake) CallsWith(s string) [][]string {
	var out [][]string
	for _, c := range f.Calls() {
		if strings.Contains(strings.Join(c, " "), s) {
			out = append(out, c)
		}
	}
	return out
}

// Isolate points HOME and the XDG folders at a temp folder, so state files (watches,
// sizes, prompts) never touch the real ones. It returns that HOME.
func Isolate(t testing.TB) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	return home
}
