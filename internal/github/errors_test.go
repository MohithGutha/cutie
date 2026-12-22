package github

import (
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

func TestEveryStatusHasALabel(t *testing.T) {
	want := map[Status]string{StatusDraft: "draft", StatusInReview: "in review", StatusNeedsWork: "needs work",
		StatusApproved: "approved", StatusToReview: "to review", StatusReviewedUpdated: "new commits",
		StatusReviewed: "reviewed", Status(99): "?"}
	for s, label := range want {
		if s.Label() != label {
			t.Errorf("Status(%d).Label() = %q, want %q", s, s.Label(), label)
		}
	}
}

func TestGhFailureWithoutAGraphQLBody(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "gh", testutil.Rule{Match: "graphql", Stderr: "gh: not logged in", Exit: 4})
	if _, err := NewFetcher("", "").Fetch(); err == nil || !strings.Contains(err.Error(), "not logged in") {
		t.Fatalf("err = %v", err)
	}
}

func TestResponseWithoutData(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "gh", testutil.Rule{Match: "graphql", Stdout: `{}`})
	if _, err := NewFetcher("", "").Fetch(); err == nil || err.Error() != "GitHub: response without data" {
		t.Fatalf("err = %v", err)
	}
}

func TestDetailFailureKeepsTheListRate(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "gh",
		testutil.Rule{Match: "viewer { login }", Stdout: listJSON(node("A", t1), "", "")},
		testutil.Rule{Match: "nodes(ids:", Stdout: `{"errors":[{"message":"timeout"}]}`, Exit: 1},
	)
	s, err := NewFetcher("", "").Fetch()
	if err == nil || err.Error() != "GitHub: timeout" || s.Rate.Remaining != 4000 {
		t.Fatalf("snapshot %+v err %v", s, err)
	}
}

func TestFetchRateLimitFailure(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "gh", testutil.Rule{Match: "rate_limit", Exit: 1})
	if _, err := FetchRateLimit(); err == nil {
		t.Fatal("expected an error")
	}
}

func TestCIIsNotRunningWithoutCommitsOrRollup(t *testing.T) {
	if ciRunning(rawPR{}) {
		t.Fatal("no commits: not running")
	}
	if ciRunning(raw(t, `{"commits":{"nodes":[{"commit":{"committedDate":"2026-11-01T10:00:00Z"}}]}}`)) {
		t.Fatal("no rollup: not running")
	}
}
