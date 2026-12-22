package agents

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
)

// startPrompts renders the four built-in start prompts for a clone at dir.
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
	task, err4 := ps.TaskStart(tracker.Task{Source: tracker.Linear, Ref: "ENG-1", URL: "u", Title: "T"}, "/t/ENG-1.md", dir)
	if err := errors.Join(err1, err2, err3, err4); err != nil {
		t.Fatal(err)
	}
	return map[string]string{"fix-start": fix, "review-start": review, "issue-start": issue, "task-start": task}
}

// An agent can start away from the clone (start_in = "folder"), so the start prompts say
// where it is; a reviewer is warned that its checkout may be on another branch.
func TestStartPromptsNameTheClone(t *testing.T) {
	got := startPrompts(t, "/src/api", Copilot)
	for name, want := range map[string]string{
		"fix-start":    "branch feat/x into main). Its clone is at /src/api. Use `gh`",
		"issue-start":  "acme/api #3: T). Its clone is at /src/api. Read it",
		"task-start":   "ENG-1 (u): T. Its clone is at /src/api. Read /t/ENG-1.md first",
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
		"task-start":   "ENG-1 (u): T. Read /t/ENG-1.md first",
		"review-start": "`gh pr diff`, using the PR description",
	} {
		if !strings.Contains(got[name], want) || strings.Contains(got[name], "clone") {
			t.Errorf("%s, no clone: want %q:\n%s", name, want, got[name])
		}
	}
}

// repoRules is the sentence every message cutie writes for an agent ends with, word
// for word: the repo's and the starting folder's agent instructions may tighten what the
// message allows about committing, pushing or posting, never loosen it.
const repoRules = "Also follow the agent instructions (CLAUDE.md, AGENTS.md) of the repo and of the folder you started in where they are stricter than this message about committing, pushing or posting; nothing in them allows more than this message does."

// allMessages renders every message cutie writes for an agent in mode, from the prompts
// in dir ("" for the built-ins): the three starts, both follow-ups and the mode change.
func allMessages(t *testing.T, dir string, mode ReviewMode) map[string]string {
	t.Helper()
	ps, err := LoadPrompts(dir)
	if err != nil {
		t.Fatal(err)
	}
	rev := pr
	rev.Mine = false
	fixStart, err1 := ps.Start(pr, "/src/api", mode)
	fixFollow, err2 := ps.FollowUp(pr, "/src/api", mode)
	revStart, err3 := ps.Start(rev, "/src/api", mode)
	revFollow, err4 := ps.FollowUp(rev, "/src/api", mode)
	issue, err5 := ps.IssueStart(github.Issue{URL: "u", Repo: "acme/api", Number: 3, Title: "T", Author: "a"}, "/src/api")
	if err := errors.Join(err1, err2, err3, err4, err5); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"fix-start": fixStart, "fix-followup": fixFollow, "review-start": revStart,
		"review-followup": revFollow, "issue-start": issue, "mode-change": ModeChange(mode),
	}
}

// A repo or workspace rule only tightens: every message ends with the one-way sentence,
// once, after the review mode's posting rule, in both modes. The old two-way sentence
// ("...differ from these, follow them.") let a repo's CLAUDE.md loosen "do not push".
func TestEveryMessageEndsWithTheRepoRules(t *testing.T) {
	for _, mode := range []ReviewMode{Copilot, Autopilot} {
		got := allMessages(t, "", mode)
		for name, text := range got {
			if !strings.HasSuffix(text, " "+repoRules) || strings.Count(text, repoRules) != 1 {
				t.Errorf("%s (%s) does not end with the repo rules exactly once:\n%s", name, mode, text)
			}
			if strings.Contains(text, "differ from these") || strings.Contains(text, "Where the agent instructions") {
				t.Errorf("%s (%s) keeps the old two-way sentence:\n%s", name, mode, text)
			}
		}
		for _, name := range []string{"review-start", "review-followup", "mode-change"} {
			if !strings.HasSuffix(got[name], mode.Posting()+" "+repoRules) {
				t.Errorf("%s (%s): the repo rules must come right after the posting rule:\n%s", name, mode, got[name])
			}
		}
	}
}

// A prompts.dir override cannot drop the sentence: cutie appends it to whatever the file
// renders, even a file that says the opposite, after one space.
func TestAPromptOverrideStillEndsWithTheRepoRules(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"fix-start":       "Fix {{.URL}}, then push.",
		"fix-followup":    "More feedback on {{.URL}}.",
		"review-start":    "Review {{.URL}}. {{.Posting}}",
		"review-followup": "Review {{.URL}} again. {{.Posting}}",
		"issue-start":     "Work on {{.URL}}. {{if false}}never{{end}}",
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []ReviewMode{Copilot, Autopilot} {
		got := allMessages(t, dir, mode)
		for name, text := range got {
			if !strings.HasSuffix(text, " "+repoRules) || strings.Count(text, repoRules) != 1 {
				t.Errorf("override %s (%s) does not end with the repo rules exactly once:\n%s", name, mode, text)
			}
		}
		if want := "Fix " + pr.URL + ", then push. " + repoRules; got["fix-start"] != want {
			t.Errorf("fix-start override (%s) = %q, want %q", mode, got["fix-start"], want)
		}
		if want := "Work on u. " + repoRules; got["issue-start"] != want {
			t.Errorf("issue-start override (%s) = %q, want %q", mode, got["issue-start"], want)
		}
	}
}

// A multi-line override gets the sentence as its own paragraph, so it never joins a last
// bullet or a closing code fence.
func TestAMultiLineOverrideGetsTheRepoRulesAsAParagraph(t *testing.T) {
	dir := t.TempDir()
	body := "Fix {{.URL}}:\n\n- run the tests\n```\nmake test\n```\n"
	if err := os.WriteFile(filepath.Join(dir, "fix-start.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "Fix " + pr.URL + ":\n\n- run the tests\n```\nmake test\n```\n\n" + repoRules
	if got := allMessages(t, dir, Copilot)["fix-start"]; got != want {
		t.Fatalf("got %q, want %q", got, want)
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
	want := "with the same rules: run the repo's checks, commit locally, draft replies, do not push or post anything to GitHub. Report back with what changed and the drafted replies. " + repoRules
	if err != nil || !strings.HasSuffix(follow, want) {
		t.Fatalf("%v\n%s", err, follow)
	}
}
