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
		{"mine PR", Name(github.PR{RepoName: "api", Number: 412, Mine: true}), "fix-api-412"},
		{"review PR", Name(github.PR{RepoName: "api", Number: 409}), "rev-api-409"},
		{"issue", IssueName(github.Issue{RepoName: "web", Number: 7}), "iss-web-7"},
		{"lowercased, odd characters become one dash", Name(github.PR{RepoName: "My_Repo.JS", Number: 1, Mine: true}), "fix-my-repo-js-1"},
		{"leading/trailing junk trimmed", Name(github.PR{RepoName: "--x--", Number: 2}), "rev-x-2"},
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

func TestNameFitsHerdrLimit(t *testing.T) {
	long := Name(github.PR{RepoName: "acme-be-customer-portal-service", Number: 12345, Mine: true})
	if len(long) > 32 {
		t.Fatalf("%q is %d chars, want ≤ 32", long, len(long))
	}
	if long != "fix-acme-be-customer-porta-12345" {
		t.Fatalf("got %q", long)
	}
	// A cut that lands on a dash does not leave a double dash.
	cut := Name(github.PR{RepoName: "aaaaaaaaaaaaaaaaaaaaaaa-bbbbbbbb", Number: 1, Mine: true})
	if strings.Contains(cut, "--") || len(cut) > 32 {
		t.Fatalf("got %q", cut)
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

	rev := github.PR{HeadOID: "abc"}
	if Baseline(rev) != "abc" || Triggered(rev, "abc") {
		t.Fatal("review PR at the reviewed head must not trigger")
	}
	if !Triggered(rev, "old") {
		t.Fatal("review PR with a new head must trigger")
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
	start, err := ps.Start(pr, "")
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
	follow, err := ps.FollowUp(rev, "")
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
	if got, _ := ps.Start(pr, ""); got != "custom acme/api#412 0123456" {
		t.Fatalf("override = %q", got)
	}
	rev := pr
	rev.Mine = false
	if got, _ := ps.Start(rev, ""); !strings.HasPrefix(got, "Review the pull request") {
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
	if _, err := ps.Start(pr, ""); err == nil {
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
