package agents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/clone"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
)

func TestIsReview(t *testing.T) {
	rev := pr
	rev.Mine = false
	if !IsReview(Name(rev)) || IsReview(Name(pr)) || IsReview("review-notes") || IsReview("") {
		t.Fatal("only names cutie gives review agents are reviews")
	}
}

// IsOwn tells cutie's fix, review, issue, task and clone agents from agents you named
// yourself; the agents.max_running cap counts only these.
func TestIsOwn(t *testing.T) {
	rev := pr
	rev.Mine = false
	for _, n := range []string{Name(pr), Name(rev), IssueName(github.Issue{Repo: "acme/api", Number: 3}),
		TaskName(tracker.Task{Source: tracker.ClickUp, Ref: "CU-86abc"}), TaskName(tracker.Task{Source: tracker.Linear, Ref: "ENG-1"}),
		clone.AgentName("api")} {
		if !IsOwn(n) {
			t.Errorf("%q is cutie's", n)
		}
	}
	for _, n := range []string{"", "fix", "fixer", "review-notes", "issue-7", "cue", "linter", "clone-api", "my-fix-acme_api-1"} {
		if IsOwn(n) {
			t.Errorf("%q is not cutie's", n)
		}
	}
}

// The review prompts carry the mode's posting rule; fix prompts never post reviews.
func TestReviewModesSetThePostingRule(t *testing.T) {
	if !strings.HasPrefix(Copilot.Posting(), "Copilot: draft the review") || !strings.Contains(Copilot.Posting(), "only after I approve") {
		t.Fatalf("copilot: %q", Copilot.Posting())
	}
	if !strings.HasPrefix(Autopilot.Posting(), "Autopilot: act without waiting for me") {
		t.Fatalf("autopilot: %q", Autopilot.Posting())
	}
	if ReviewMode("").Posting() != Copilot.Posting() || ReviewMode("other").Posting() != Copilot.Posting() {
		t.Fatal("anything but autopilot is copilot")
	}
	if got := ModeChange(Autopilot); !strings.HasPrefix(got, "The review mode for this PR changed") || !strings.HasSuffix(got, Autopilot.Posting()+" "+repoRules) {
		t.Fatalf("mode change = %q", got)
	}

	ps, err := LoadPrompts("") // built-ins only
	if err != nil {
		t.Fatal(err)
	}
	rev := pr
	rev.Mine = false
	for _, mode := range []ReviewMode{Copilot, Autopilot} {
		start, _ := ps.Start(rev, "", mode)
		follow, _ := ps.FollowUp(rev, "", mode)
		// Both end with the repo rules, which come after the posting rule.
		if !strings.Contains(start, mode.Posting()) || !strings.HasSuffix(follow, mode.Posting()+" "+repoRules) {
			t.Errorf("%s: review prompts lack the rule:\n%s\n%s", mode, start, follow)
		}
	}
	if fix, _ := ps.Start(pr, "", Autopilot); strings.Contains(fix, "Autopilot") {
		t.Errorf("a fix prompt has no posting rule:\n%s", fix)
	}
}

func TestAReviewPromptWithoutThePostingRuleIsRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "review-followup.md"), []byte("Re-review {{.URL}}. Do not post anything."), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadPrompts(dir)
	if err == nil || !strings.Contains(err.Error(), filepath.Join(dir, "review-followup.md")) || !strings.Contains(err.Error(), "{{.Posting}}") {
		t.Fatalf("err = %v", err)
	}
	// A fix prompt without it is fine: fix agents do not post reviews.
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fix-start.md"), []byte("Fix {{.URL}}."), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPrompts(dir); err != nil {
		t.Fatal(err)
	}
}
