package github

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

func TestReRequestedReview(t *testing.T) {
	js := `{` + head + `,"reviews":{"nodes":[
		{"state":"COMMENTED","submittedAt":"2026-11-01T11:00:00Z","commit":{"oid":"h2"},"author":{"login":"you","__typename":"User"}}]}}`
	p := convert(raw(t, js), "you", false, true)
	if p.Status != StatusReRequested || p.Status.Label() != "re-review" || !p.Status.Actionable() {
		t.Fatalf("reviewed and requested again: %s", p.Status.Label())
	}
	if !p.MyLastReview.Equal(time.Date(2026, 11, 1, 11, 0, 0, 0, time.UTC)) {
		t.Fatalf("MyLastReview = %v", p.MyLastReview)
	}
}

// Feedback from a reviewer who has approved since, or whom you re-requested, does not
// wait on you; a thread whose last word is a re-requested reviewer's waits on them.
func TestFeedbackFromApprovedOrReRequestedReviewers(t *testing.T) {
	late := `"2026-11-01T12:00:00Z"` // after the last push at 10:00
	js := `{` + head + `,
		"reviewRequests":{"nodes":[{"requestedReviewer":{"__typename":"User","login":"rq"}},{"requestedReviewer":{"__typename":"Team","name":"team"}}]},
		"reviews":{"nodes":[
			{"state":"CHANGES_REQUESTED","submittedAt":` + late + `,"author":{"login":"ok","__typename":"User"}},
			{"state":"APPROVED","submittedAt":` + late + `,"author":{"login":"ok","__typename":"User"}},
			{"state":"COMMENTED","submittedAt":` + late + `,"author":{"login":"rq","__typename":"User"}}]},
		"comments":{"nodes":[{"createdAt":` + late + `,"author":{"login":"ok","__typename":"User"}}]},
		"reviewThreads":{"nodes":[{"isResolved":false,"comments":{"nodes":[{"author":{"login":"rq"},"body":"x"}]},"last":{"nodes":[{"author":{"login":"rq"}}]}}]}}`
	p := convert(raw(t, js), "me", true, false)
	if p.Status != StatusInReview || p.Open() != 0 || !p.Threads[0].OnReviewer {
		t.Fatalf("nothing waits on you: %s open %d", p.Status.Label(), p.Open())
	}
	if !p.LastFeedback.Equal(time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("their feedback still counts as feedback: %v", p.LastFeedback)
	}
	// A later change request takes the approval back, so the reviewer's comment is work again.
	js2 := `{` + head + `,"reviews":{"nodes":[
			{"state":"APPROVED","submittedAt":"2026-11-01T09:00:00Z","author":{"login":"ok","__typename":"User"}},
			{"state":"DISMISSED","submittedAt":"2026-11-01T09:30:00Z","author":{"login":"ok","__typename":"User"}}]},
		"comments":{"nodes":[{"createdAt":` + late + `,"author":{"login":"ok","__typename":"User"}}]}}`
	if p := convert(raw(t, js2), "me", true, false); p.Status != StatusNeedsWork {
		t.Fatalf("a dismissed approval is not an approval: %s", p.Status.Label())
	}
}

func TestIssueLinkedPRs(t *testing.T) {
	i := convertIssue(rawIssueJSON(t, `{"number":3,"title":"T","url":"u","repository":{"nameWithOwner":"acme/web","name":"web"},
		"closedByPullRequestsReferences":{"nodes":[
			{"number":7,"url":"p7","state":"MERGED","isDraft":false,"repository":{"nameWithOwner":"acme/web"}},
			{"number":8,"url":"p8","state":"CLOSED","isDraft":false,"repository":{"nameWithOwner":"acme/web"}},
			{"number":0},
			{"number":9,"url":"p9","state":"OPEN","isDraft":true,"repository":{"nameWithOwner":"acme/api"}}]}}`))
	want := []LinkedPR{{Repo: "acme/web", Number: 7, URL: "p7", State: "MERGED"}, {Repo: "acme/api", Number: 9, URL: "p9", State: "OPEN", IsDraft: true}}
	if len(i.Linked) != 2 || i.Linked[0] != want[0] || i.Linked[1] != want[1] {
		t.Fatalf("closed and empty references are left out: %+v", i.Linked)
	}
}

func TestLatestRelease(t *testing.T) {
	gh := testutil.NewFake(t, testutil.BinDir(t), "gh", testutil.Rule{Match: "releases/latest", Stdout: "v0.3.0\n"})
	if tag, err := LatestRelease("acme/tool"); err != nil || tag != "v0.3.0" {
		t.Fatalf("tag %q %v", tag, err)
	}
	if c := gh.CallsWith("api repos/acme/tool/releases/latest --jq .tag_name"); len(c) != 1 {
		t.Fatalf("calls = %q", gh.Calls())
	}
}

func rawIssueJSON(t *testing.T, js string) rawIssue {
	t.Helper()
	var r rawIssue
	if err := json.Unmarshal([]byte(js), &r); err != nil {
		t.Fatal(err)
	}
	return r
}
