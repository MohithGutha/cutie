package agents

import (
	"errors"
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/github"
)

// startPrompts renders the three built-in start prompts for a clone at dir.
func startPrompts(t *testing.T, dir string, mode ReviewMode) map[string]string {
	t.Helper()
	ps, err := LoadPrompts("")
	if err != nil {
		t.Fatal(err)
	}
	rev := pr
	rev.Mine = false
	fix, err1 := ps.Start(pr, dir, mode)
	review, err2 := ps.Start(rev, dir, mode)
	issue, err3 := ps.IssueStart(github.Issue{URL: "u", Repo: "acme/api", Number: 3, Title: "T", Author: "a"}, dir)
	if err := errors.Join(err1, err2, err3); err != nil {
		t.Fatal(err)
	}
	return map[string]string{"fix-start": fix, "review-start": review, "issue-start": issue}
}

// An agent can start away from the clone (start_in = "folder"), so the start prompts say
// where it is; a reviewer is warned that its checkout may be on another branch.
func TestStartPromptsNameTheClone(t *testing.T) {
	got := startPrompts(t, "/src/api", Copilot)
	for name, want := range map[string]string{
		"fix-start":    "branch feat/x into main). Its clone is at /src/api. Use `gh`",
		"issue-start":  "acme/api #3: T). Its clone is at /src/api. Read it",
		"review-start": "`gh pr diff`, and the code around the diff in the clone at /src/api (its checkout may be on another branch), using the PR description",
	} {
		if !strings.Contains(got[name], want) {
			t.Errorf("%s lacks %q:\n%s", name, want, got[name])
		}
	}

	// Without a known clone (the demo), nothing is said about one.
	got = startPrompts(t, "", Copilot)
	for name, want := range map[string]string{
		"fix-start":    "branch feat/x into main). Use `gh`",
		"issue-start":  "acme/api #3: T). Read it",
		"review-start": "`gh pr diff`, using the PR description",
	} {
		if !strings.Contains(got[name], want) || strings.Contains(got[name], "clone") {
			t.Errorf("%s, no clone: want %q:\n%s", name, want, got[name])
		}
	}
}

// The agent instructions of the repo, or of the folder the agent started in (a workspace
// with start_in = "folder"), win where they differ: each start prompt ends so, after the
// review mode's posting rule too.
func TestStartPromptsDeferToTheRepo(t *testing.T) {
	const last = "Where the agent instructions (CLAUDE.md, AGENTS.md) of the repo or of the folder you started in differ from these, follow them."
	for _, mode := range []ReviewMode{Copilot, Autopilot} {
		for name, text := range startPrompts(t, "/src/api", mode) {
			if !strings.HasSuffix(text, " "+last) {
				t.Errorf("%s (%s) does not end with the repo's instructions:\n%s", name, mode, text)
			}
		}
	}
}

// A follow-up on your PR repeats everything fix-start asks, for an agent whose context
// was compacted since.
func TestFixFollowUpRepeatsTheRules(t *testing.T) {
	ps, err := LoadPrompts("")
	if err != nil {
		t.Fatal(err)
	}
	follow, err := ps.FollowUp(pr, "/src/api", Copilot)
	want := "with the same rules: run the repo's checks, commit locally, draft replies, do not push or post anything to GitHub. Report back with what changed and the drafted replies."
	if err != nil || !strings.HasSuffix(follow, want) {
		t.Fatalf("%v\n%s", err, follow)
	}
}
