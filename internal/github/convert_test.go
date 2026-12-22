package github

import (
	"encoding/json"
	"testing"
)

// raw builds a rawPR from JSON in GitHub's GraphQL shape.
func raw(t *testing.T, js string) rawPR {
	t.Helper()
	var r rawPR
	if err := json.Unmarshal([]byte(js), &r); err != nil {
		t.Fatalf("bad fixture: %v\n%s", err, js)
	}
	return r
}

const head = `"id":"P1","number":7,"title":"T","url":"u","headRefName":"feat","baseRefName":"main","headRefOid":"h2",
"repository":{"nameWithOwner":"acme/api","name":"api"},"author":{"login":"me","__typename":"User"},
"commits":{"nodes":[{"commit":{"committedDate":"2026-11-01T10:00:00Z"}}]}`

func TestStatusRules(t *testing.T) {
	cases := []struct {
		name      string
		mine      bool
		requested bool // the requested search lists the PR
		js        string
		want      Status
	}{
		{"review: never reviewed", false, true, `{` + head + `}`, StatusToReview},
		{"review: reviewed an older head", false, false, `{` + head + `,"reviews":{"nodes":[
			{"state":"APPROVED","submittedAt":"2026-11-01T09:00:00Z","commit":{"oid":"h1"},"author":{"login":"you","__typename":"User"}}]}}`, StatusReviewedUpdated},
		{"review: reviewed the current head", false, false, `{` + head + `,"reviews":{"nodes":[
			{"state":"COMMENTED","submittedAt":"2026-11-01T09:00:00Z","commit":{"oid":"h1"},"author":{"login":"you","__typename":"User"}},
			{"state":"APPROVED","submittedAt":"2026-11-01T11:00:00Z","commit":{"oid":"h2"},"author":{"login":"you","__typename":"User"}}]}}`, StatusReviewed},
		{"review: a pending review does not count", false, true, `{` + head + `,"reviews":{"nodes":[
			{"state":"PENDING","submittedAt":"2026-11-01T11:00:00Z","commit":{"oid":"h2"},"author":{"login":"you","__typename":"User"}}]}}`, StatusToReview},
		{"mine: draft wins over feedback", true, false, `{` + head + `,"isDraft":true,"comments":{"nodes":[
			{"createdAt":"2026-11-01T12:00:00Z","author":{"login":"rev","__typename":"User"}}]}}`, StatusDraft},
		{"mine: open thread waits on me", true, false, `{` + head + `,"reviewThreads":{"nodes":[
			{"isResolved":false,"path":"a.go","line":3,"comments":{"nodes":[{"author":{"login":"rev"},"body":"why"}]},"last":{"nodes":[{"author":{"login":"rev"}}]}}]}}`, StatusNeedsWork},
		{"mine: I replied last, nothing newer", true, false, `{` + head + `,"reviewThreads":{"nodes":[
			{"isResolved":false,"comments":{"nodes":[{"author":{"login":"rev"},"body":"why"}]},"last":{"nodes":[{"author":{"login":"me"}}]}}]}}`, StatusInReview},
		{"mine: resolved threads are ignored", true, false, `{` + head + `,"reviewThreads":{"nodes":[
			{"isResolved":true,"comments":{"nodes":[{"author":{"login":"rev"},"body":"x"}]},"last":{"nodes":[{"author":{"login":"rev"}}]}}]}}`, StatusInReview},
		{"mine: comment after my last push", true, false, `{` + head + `,"comments":{"nodes":[
			{"createdAt":"2026-11-01T12:00:00Z","author":{"login":"rev","__typename":"User"}}]}}`, StatusNeedsWork},
		{"mine: comment before my last push", true, false, `{` + head + `,"comments":{"nodes":[
			{"createdAt":"2026-11-01T08:00:00Z","author":{"login":"rev","__typename":"User"}}]}}`, StatusInReview},
		{"mine: bot comments are not feedback", true, false, `{` + head + `,"comments":{"nodes":[
			{"createdAt":"2026-11-01T12:00:00Z","author":{"login":"codecov","__typename":"Bot"}},
			{"createdAt":"2026-11-01T12:00:00Z","author":{"login":"renovate[bot]","__typename":"User"}}]}}`, StatusInReview},
		{"mine: my own comments are not feedback", true, false, `{` + head + `,"comments":{"nodes":[
			{"createdAt":"2026-11-01T12:00:00Z","author":{"login":"me","__typename":"User"}}]}}`, StatusInReview},
		{"mine: changes requested after my push", true, false, `{` + head + `,"reviewDecision":"CHANGES_REQUESTED","reviews":{"nodes":[
			{"state":"CHANGES_REQUESTED","submittedAt":"2026-11-01T12:00:00Z","author":{"login":"rev","__typename":"User"}}]}}`, StatusNeedsWork},
		{"mine: changes requested, already addressed by a later push", true, false, `{` + head + `,"reviewDecision":"CHANGES_REQUESTED","reviews":{"nodes":[
			{"state":"CHANGES_REQUESTED","submittedAt":"2026-11-01T09:00:00Z","author":{"login":"rev","__typename":"User"}}]}}`, StatusInReview},
		{"mine: an approval is not feedback", true, false, `{` + head + `,"reviewDecision":"APPROVED","reviews":{"nodes":[
			{"state":"APPROVED","submittedAt":"2026-11-01T12:00:00Z","author":{"login":"rev","__typename":"User"}}]}}`, StatusApproved},
		{"mine: nothing yet", true, false, `{` + head + `}`, StatusInReview},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := convert(raw(t, c.js), "you", c.mine, c.requested)
			if p.Status != c.want {
				t.Fatalf("status = %s, want %s", p.Status.Label(), c.want.Label())
			}
		})
	}
}

func TestConvertFields(t *testing.T) {
	p := convert(raw(t, `{`+head+`,"isDraft":false,"reviewDecision":"REVIEW_REQUIRED",
		"author":{"login":"dependabot[bot]","__typename":"Bot"},
		"reviewRequests":{"nodes":[{"requestedReviewer":{"__typename":"User","login":"ann"}},{"requestedReviewer":{"__typename":"Team","name":"core-team"}}]},
		"latestReviews":{"nodes":[{"state":"COMMENTED","author":{"login":"bob"}}]},
		"commits":{"nodes":[{"commit":{"committedDate":"2026-11-01T10:00:00Z","statusCheckRollup":{"state":"FAILURE","contexts":{"nodes":[
			{"__typename":"CheckRun","name":"test","status":"COMPLETED","conclusion":"FAILURE"},
			{"__typename":"StatusContext","context":"ci/legacy","state":"SUCCESS"}]}}}}]}}`), "you", true, false)

	if p.Key() != "acme/api#7" || p.Repo != "acme/api" || p.RepoName != "api" || p.Branch != "feat" || p.Base != "main" {
		t.Fatalf("identity fields wrong: %+v", p)
	}
	if !p.IsBot || p.Author != "dependabot[bot]" {
		t.Fatalf("bot author not detected: %+v", p)
	}
	if p.CI != "FAILURE" || len(p.Checks) != 2 || p.Checks[0] != (Check{"test", CheckFail}) || p.Checks[1] != (Check{"ci/legacy", CheckPass}) {
		t.Fatalf("checks = %+v (CI %s)", p.Checks, p.CI)
	}
	want := []Reviewer{{"bob", "COMMENTED", "user"}, {"ann", "REQUESTED", "user"}, {"core-team", "REQUESTED", "team"}}
	if len(p.Reviewers) != 3 || p.Reviewers[0] != want[0] || p.Reviewers[1] != want[1] || p.Reviewers[2] != want[2] {
		t.Fatalf("reviewers = %+v", p.Reviewers)
	}
}

func TestOpenCountsOnlyThreadsWaitingOnTheAuthor(t *testing.T) {
	p := PR{Threads: []Thread{{OnReviewer: true}, {OnReviewer: false}, {OnReviewer: false}}}
	if p.Unresolved() != 3 || p.Open() != 2 {
		t.Fatalf("unresolved %d open %d", p.Unresolved(), p.Open())
	}
}

func TestCheckState(t *testing.T) {
	cases := []struct {
		typename, status, conclusion, state string
		want                                CheckState
	}{
		{"StatusContext", "", "", "SUCCESS", CheckPass},
		{"StatusContext", "", "", "PENDING", CheckPending},
		{"StatusContext", "", "", "EXPECTED", CheckPending},
		{"StatusContext", "", "", "ERROR", CheckFail},
		{"CheckRun", "IN_PROGRESS", "", "", CheckPending},
		{"CheckRun", "COMPLETED", "SUCCESS", "", CheckPass},
		{"CheckRun", "COMPLETED", "SKIPPED", "", CheckSkip},
		{"CheckRun", "COMPLETED", "NEUTRAL", "", CheckSkip},
		{"CheckRun", "COMPLETED", "TIMED_OUT", "", CheckFail},
	}
	for _, c := range cases {
		if got := checkState(c.typename, c.status, c.conclusion, c.state); got != c.want {
			t.Errorf("%+v: got %d", c, got)
		}
	}
}

func TestStatusOrdering(t *testing.T) {
	order := []Status{StatusNeedsWork, StatusToReview, StatusInReview, StatusApproved, StatusReviewedUpdated, StatusReviewed, StatusDraft}
	for i := 1; i < len(order); i++ {
		if order[i-1].Urgency() >= order[i].Urgency() {
			t.Errorf("%s should be more urgent than %s", order[i-1].Label(), order[i].Label())
		}
	}
	if StatusReRequested.Urgency() != StatusNeedsWork.Urgency() {
		t.Error("a re-request is as urgent as needs work")
	}
	for s, want := range map[Status]bool{StatusNeedsWork: true, StatusToReview: true, StatusReRequested: true,
		StatusReviewedUpdated: false, StatusInReview: false, StatusApproved: false, StatusReviewed: false, StatusDraft: false} {
		if s.Actionable() != want {
			t.Errorf("%s actionable = %v", s.Label(), !want)
		}
	}
}
