package agents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/github"
)

func TestNamesAndTabLabels(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"mine PR", Name(github.PR{Repo: "acme/api", Number: 412, Mine: true}), "fix-acme_api-412"},
		{"review PR", Name(github.PR{Repo: "acme/api", Number: 409}), "rev-acme_api-409"},
		{"issue", IssueName(github.Issue{Repo: "acme/web", Number: 7}), "iss-acme_web-7"},
		{"same name, other owner", Name(github.PR{Repo: "me/api", Number: 412, Mine: true}), "fix-me_api-412"},
		{"dashed owner", Name(github.PR{Repo: "acme-labs/api", Number: 5}), "rev-acme-labs_api-5"},
		{"dashed repo", Name(github.PR{Repo: "acme/labs-api", Number: 5}), "rev-acme_labs-api-5"},
		{"lowercased, odd characters become one dash", Name(github.PR{Repo: "Acme/My_Repo.JS", Number: 1, Mine: true}), "fix-acme_my-repo-js-1"},
		{"leading/trailing junk trimmed", Name(github.PR{Repo: "-x/y--", Number: 2}), "rev-x_y-2"},
		{"mine tab", TabLabel(github.PR{Number: 5, Mine: true}), "fix #5"},
		{"review tab", TabLabel(github.PR{Number: 5}), "review #5"},
		{"issue tab", IssueTabLabel(github.Issue{Number: 9}), "issue #9"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
}

// The owner and the repo are joined by "_", a character the slugs never hold, so a dash
// in the owner cannot pass for the boundary: acme-labs/api and acme/labs-api differ.
func TestTheOwnerRepoBoundaryKeepsNamesApart(t *testing.T) {
	a, b := github.PR{Repo: "acme-labs/api", Number: 5}, github.PR{Repo: "acme/labs-api", Number: 5}
	if Name(a) == Name(b) {
		t.Fatalf("two repos share the review agent %q", Name(a))
	}
	a.Mine, b.Mine = true, true
	if Name(a) == Name(b) {
		t.Fatalf("two repos share the fix agent %q", Name(a))
	}
	if x, y := IssueName(github.Issue{Repo: a.Repo, Number: 5}), IssueName(github.Issue{Repo: b.Repo, Number: 5}); x == y {
		t.Fatalf("two repos share the issue agent %q", x)
	}
}

func TestLongNamesFitHerdrAndStayDistinct(t *testing.T) {
	a := Name(github.PR{Repo: "acme-industries/customer-portal-service", Number: 12345, Mine: true})
	b := Name(github.PR{Repo: "acme-industries/customer-portal-web", Number: 12345, Mine: true})
	for _, n := range []string{a, b} {
		if len(n) > 32 || !strings.HasPrefix(n, "fix-acme-industries_") || !strings.HasSuffix(n, "-12345") || strings.Contains(n, "--") {
			t.Fatalf("%q (%d chars)", n, len(n))
		}
	}
	if a == b {
		t.Fatalf("two long repos that begin alike got one name: %q", a)
	}
	if a != Name(github.PR{Repo: "Acme-Industries/Customer-Portal-Service", Number: 12345, Mine: true}) {
		t.Fatal("the hash ignores letter case, like the rest of the name")
	}
	// The 21 characters kept of "aaaa…(20)_bbbb…" end on the "_" between owner and name.
	if n := Name(github.PR{Repo: strings.Repeat("a", 20) + "/" + strings.Repeat("b", 20), Number: 1, Mine: true}); len(n) > 32 || strings.Contains(n, "--") || strings.Contains(n, "_-") {
		t.Fatalf("a cut that lands on the owner's end leaves no stray separator: %q", n)
	}
}

func TestBaselineAndTriggered(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

	mine := github.PR{Mine: true}
	if got := Baseline(mine); got != "" {
		t.Fatalf("mine without feedback: baseline %q, want empty", got)
	}
	if Triggered(mine, "") {
		t.Fatal("mine without feedback must not trigger")
	}
	mine.LastFeedback = t0
	base := Baseline(mine)
	if base != "2026-11-01T10:00:00Z" {
		t.Fatalf("baseline = %q", base)
	}
	if Triggered(mine, base) {
		t.Fatal("same feedback must not trigger")
	}
	if !Triggered(mine, "") {
		t.Fatal("first feedback after an empty baseline must trigger")
	}
	mine.LastFeedback = t0.Add(time.Minute)
	if !Triggered(mine, base) {
		t.Fatal("newer feedback must trigger")
	}
	mine.LastFeedback = t0.Add(-time.Minute)
	if Triggered(mine, base) {
		t.Fatal("older feedback must not trigger")
	}

	// A PR you review triggers on a re-request, not on pushes: the baseline is your last
	// review's time while GitHub asks you to review again.
	rev := github.PR{HeadOID: "abc", Status: github.StatusReviewedUpdated, MyLastReview: t0}
	if Baseline(rev) != "" || Triggered(rev, "") || Triggered(rev, "old") {
		t.Fatal("new commits alone must not trigger a review watcher")
	}
	rev.Status = github.StatusReRequested
	if Baseline(rev) != "2026-11-01T10:00:00Z" || !Triggered(rev, "") {
		t.Fatalf("a re-request must trigger: baseline %q", Baseline(rev))
	}
	if Triggered(rev, Baseline(rev)) {
		t.Fatal("the same re-request must not trigger twice")
	}
	rev.MyLastReview = t0.Add(time.Hour) // you reviewed again and were re-requested again
	if !Triggered(rev, "2026-11-01T10:00:00Z") {
		t.Fatal("a re-request after a newer review must trigger")
	}
}

var pr = github.PR{
	URL: "https://github.com/acme/api/pull/412", Repo: "acme/api", RepoName: "api", Number: 412,
	Branch: "feat/x", Base: "main", Author: "dev", HeadOID: "0123456789abcdef", Mine: true,
}

func TestDefaultPromptsRender(t *testing.T) {
	ps, err := LoadPrompts(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	start, err := ps.Start(pr, "", Copilot)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{pr.URL, "acme/api #412", "branch feat/x into main", "Do not push"} {
		if !strings.Contains(start, want) {
			t.Errorf("fix-start lacks %q:\n%s", want, start)
		}
	}
	rev := pr
	rev.Mine = false
	follow, err := ps.FollowUp(rev, "", Copilot)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(follow, "head is now 0123456") || strings.Contains(follow, "0123456789") {
		t.Errorf("review-followup should carry the 7-char head:\n%s", follow)
	}
	issue, err := ps.IssueStart(github.Issue{URL: "u", Repo: "acme/api", Number: 3, Title: "T", Author: "a"}, "")
	if err != nil || !strings.Contains(issue, "acme/api #3: T") {
		t.Errorf("issue-start: %v\n%s", err, issue)
	}
}

func TestPromptOverrideReplacesOnlyThatPrompt(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fix-start.md"), []byte("  custom {{.Repo}}#{{.Number}} {{.HeadShort}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ps, err := LoadPrompts(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := ps.Start(pr, "", Copilot); got != "custom acme/api#412 0123456 "+repoRules {
		t.Fatalf("override = %q", got)
	}
	rev := pr
	rev.Mine = false
	if got, _ := ps.Start(rev, "", Copilot); !strings.HasPrefix(got, "Review the pull request") {
		t.Fatalf("review-start should stay the default, got %q", got)
	}
}

func TestBadPromptOverridesFail(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "fix-start.md"), []byte("{{.Nope"), 0o644)
	if _, err := LoadPrompts(dir); err == nil || !strings.Contains(err.Error(), "fix-start.md") {
		t.Fatalf("a broken template should fail naming the file, got %v", err)
	}

	dir = t.TempDir()
	os.WriteFile(filepath.Join(dir, "fix-start.md"), []byte("{{.Unknown}}"), 0o644)
	ps, err := LoadPrompts(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ps.Start(pr, "", Copilot); err == nil {
		t.Fatal("an unknown field should fail at render time")
	}
}

func TestUnreadablePromptOverride(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "fix-start.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPrompts(dir); err == nil {
		t.Fatal("a prompt path that is a folder cannot be read")
	}
}

func TestANameOfExactly32CharactersIsKeptWhole(t *testing.T) {
	n := Name(github.PR{Repo: "acme/" + strings.Repeat("x", 21), Number: 1, Mine: true})
	if n != "fix-acme_"+strings.Repeat("x", 21)+"-1" || len(n) != 32 {
		t.Fatalf("%q (%d chars)", n, len(n))
	}
}
