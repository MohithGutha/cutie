package github

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

func listJSON(mine, requested, reviewed string) string {
	return fmt.Sprintf(`{"data":{"viewer":{"login":"you"},"rateLimit":{"remaining":4000,"limit":5000,"resetAt":"2026-11-01T11:00:00Z"},
"mine":{"nodes":[%s]},"requested":{"nodes":[%s]},"reviewed":{"nodes":[%s]},
"issues":{"nodes":[{"number":3,"title":"Bug","url":"iu","repository":{"nameWithOwner":"acme/web","name":"web"},
  "author":{"login":"ann"},"labels":{"nodes":[{"name":"bug"}]},"comments":{"totalCount":2}},{}]}}}`, mine, requested, reviewed)
}

func node(id, updated string) string { return fmt.Sprintf(`{"id":%q,"updatedAt":%q}`, id, updated) }

func detailNode(id string, number int, updated, rollup string) string {
	return fmt.Sprintf(`{"id":%q,"number":%d,"title":"T%d","url":"u","updatedAt":%q,"headRefName":"b%d","baseRefName":"main","headRefOid":"h",
"repository":{"nameWithOwner":"acme/api","name":"api"},"author":{"login":"you","__typename":"User"},
"commits":{"nodes":[{"commit":{"committedDate":"2026-11-01T10:00:00Z","statusCheckRollup":{"state":%q,"contexts":{"nodes":[]}}}}]}}`,
		id, number, number, updated, number, rollup)
}

func detailJSON(nodes ...string) string {
	return `{"data":{"rateLimit":{"remaining":3990,"limit":5000,"resetAt":"2026-11-01T11:00:00Z"},"nodes":[` + strings.Join(nodes, ",") + `]}}`
}

const t1, t2 = "2026-11-01T10:00:00Z", "2026-11-01T12:00:00Z"

func idsOf(call []string) []string {
	var ids []string
	for _, a := range call {
		if strings.HasPrefix(a, "ids[]=") {
			ids = append(ids, strings.TrimPrefix(a, "ids[]="))
		}
	}
	return ids
}

func TestFetchListsDedupesAndCaches(t *testing.T) {
	bin := testutil.BinDir(t)
	allDetail := detailJSON(detailNode("A", 1, t1, "SUCCESS"), detailNode("B", 2, t1, "SUCCESS"), detailNode("C", 3, t1, "SUCCESS"))
	gh := testutil.NewFake(t, bin, "gh",
		testutil.Rule{Match: "viewer { login }", Stdout: listJSON(node("A", t1)+",{}", node("B", t1), node("B", t1)+","+node("C", t1))},
		testutil.Rule{Match: "nodes(ids:", Stdout: allDetail},
	)
	f := NewFetcher("", "")

	s, err := f.Fetch()
	if err != nil {
		t.Fatal(err)
	}
	if s.Login != "you" || s.Rate.Remaining != 3990 {
		t.Fatalf("login %q, rate %+v (want the detail query's rate)", s.Login, s.Rate)
	}
	if len(s.Mine) != 1 || s.Mine[0].Number != 1 || !s.Mine[0].Mine {
		t.Fatalf("mine = %+v", s.Mine)
	}
	if len(s.Review) != 2 || s.Review[0].Number != 2 || s.Review[1].Number != 3 || s.Review[0].Mine {
		t.Fatalf("review = %+v (B is both requested and reviewed and must appear once)", s.Review)
	}
	if s.Review[0].Status != StatusToReview || s.Review[1].Status != StatusReviewedUpdated {
		t.Fatalf("only the requested search's PRs wait on you: %s, %s", s.Review[0].Status.Label(), s.Review[1].Status.Label())
	}
	if len(s.Issues) != 1 || s.Issues[0].Key() != "acme/web#3" || s.Issues[0].Labels[0] != "bug" || s.Issues[0].Comments != 2 {
		t.Fatalf("issues = %+v (empty search nodes must be skipped)", s.Issues)
	}
	details := gh.CallsWith("nodes(ids:")
	if len(details) != 1 || strings.Join(idsOf(details[0]), ",") != "A,B,C" {
		t.Fatalf("first fetch detail calls = %d, ids %v", len(details), idsOf(details[0]))
	}

	// Nothing changed: the list is polled again, the details are not.
	if _, err := f.Fetch(); err != nil {
		t.Fatal(err)
	}
	if n := len(gh.CallsWith("nodes(ids:")); n != 1 {
		t.Fatalf("unchanged PRs were re-fetched: %d detail calls", n)
	}

	// A moved: only A is re-fetched.
	gh.SetRules(
		testutil.Rule{Match: "viewer { login }", Stdout: listJSON(node("A", t2), node("B", t1), node("C", t1))},
		testutil.Rule{Match: "nodes(ids:", Stdout: detailJSON(detailNode("A", 1, t2, "SUCCESS"))},
	)
	if _, err := f.Fetch(); err != nil {
		t.Fatal(err)
	}
	details = gh.CallsWith("nodes(ids:")
	if len(details) != 2 || strings.Join(idsOf(details[1]), ",") != "A" {
		t.Fatalf("after A moved: %d detail calls, last ids %v", len(details), idsOf(details[len(details)-1]))
	}

	// C closed: it leaves the cache, so its return is fetched again.
	gh.SetRules(
		testutil.Rule{Match: "viewer { login }", Stdout: listJSON(node("A", t2), node("B", t1), "")},
		testutil.Rule{Match: "nodes(ids:", Stdout: detailJSON()},
	)
	if s, err = f.Fetch(); err != nil || len(s.Review) != 1 {
		t.Fatalf("after C closed: review %+v err %v", s.Review, err)
	}
	gh.SetRules(
		testutil.Rule{Match: "viewer { login }", Stdout: listJSON(node("A", t2), node("B", t1), node("C", t1))},
		testutil.Rule{Match: "nodes(ids:", Stdout: detailJSON(detailNode("C", 3, t1, "SUCCESS"))},
	)
	if _, err := f.Fetch(); err != nil {
		t.Fatal(err)
	}
	details = gh.CallsWith("nodes(ids:")
	if got := strings.Join(idsOf(details[len(details)-1]), ","); got != "C" {
		t.Fatalf("a reopened PR should be fetched again, last ids %q", got)
	}
}

func TestFetchRefetchesWhileCIRuns(t *testing.T) {
	bin := testutil.BinDir(t)
	gh := testutil.NewFake(t, bin, "gh",
		testutil.Rule{Match: "viewer { login }", Stdout: listJSON(node("A", t1), "", "")},
		testutil.Rule{Match: "nodes(ids:", Stdout: detailJSON(detailNode("A", 1, t1, "PENDING"))},
	)
	f := NewFetcher("", "")
	for range 3 {
		if _, err := f.Fetch(); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(gh.CallsWith("nodes(ids:")); n != 3 {
		t.Fatalf("a PR with running CI should be re-fetched every poll, got %d detail calls", n)
	}
}

func TestFetchBatchesDetails(t *testing.T) {
	bin := testutil.BinDir(t)
	var nodes []string
	for i := range 45 {
		nodes = append(nodes, node(fmt.Sprintf("N%d", i), t1))
	}
	gh := testutil.NewFake(t, bin, "gh",
		testutil.Rule{Match: "viewer { login }", Stdout: listJSON(strings.Join(nodes, ","), "", "")},
		testutil.Rule{Match: "nodes(ids:", Stdout: detailJSON()},
	)
	if _, err := NewFetcher("", "").Fetch(); err != nil {
		t.Fatal(err)
	}
	calls := gh.CallsWith("nodes(ids:")
	if len(calls) != 3 || len(idsOf(calls[0])) != 20 || len(idsOf(calls[2])) != 5 {
		t.Fatalf("45 PRs should go in batches of 20/20/5, got %d calls", len(calls))
	}
}

func TestFetchSurfacesGraphQLErrors(t *testing.T) {
	bin := testutil.BinDir(t)
	testutil.NewFake(t, bin, "gh", testutil.Rule{Match: "viewer { login }", Stdout: `{"errors":[{"message":"Bad credentials"}]}`, Exit: 1})
	if _, err := NewFetcher("", "").Fetch(); err == nil || err.Error() != "GitHub: Bad credentials" {
		t.Fatalf("err = %v", err)
	}
}

// With no scope the searches cover every repo you can see, as upstream cutie's did.
func TestSearchesAndScope(t *testing.T) {
	want := []string{
		"-f", "mine=is:pr is:open author:@me archived:false",
		"-f", "requested=is:pr is:open review-requested:@me archived:false",
		"-f", "reviewed=is:pr is:open reviewed-by:@me -author:@me archived:false",
		"-f", "issues=is:issue is:open assignee:@me archived:false",
	}
	if got := searches(""); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("searches = %q", got)
	}
	for _, s := range searches("user:acme -repo:acme/old") {
		if s != "-f" && !strings.HasSuffix(s, " archived:false user:acme -repo:acme/old") {
			t.Fatalf("a scope narrows every search: %q", s)
		}
	}
	for _, v := range []string{"$mine", "$requested", "$reviewed", "$issues"} {
		if !strings.Contains(listQuery, "search(query: "+v) {
			t.Errorf("list query does not search %s", v)
		}
	}

	gh := testutil.NewFake(t, testutil.BinDir(t), "gh",
		testutil.Rule{Match: "viewer { login }", Stdout: listJSON("", "", "")})
	if _, err := NewFetcher("", "user:acme").Fetch(); err != nil {
		t.Fatal(err)
	}
	call := strings.Join(gh.Calls()[0], "|")
	if !strings.Contains(call, "|-f|mine=is:pr is:open author:@me archived:false user:acme|") {
		t.Fatalf("gh was not given the scoped searches: %q", call)
	}
}

func TestFetchRateLimitOverREST(t *testing.T) {
	bin := testutil.BinDir(t)
	testutil.NewFake(t, bin, "gh", testutil.Rule{Match: "rate_limit", Stdout: `{"resources":{"graphql":{"limit":5000,"remaining":12,"reset":1798000000}}}`})
	r, err := FetchRateLimit()
	if err != nil || r.Remaining != 12 || r.Limit != 5000 || r.ResetAt.Unix() != 1798000000 {
		t.Fatalf("rate %+v err %v", r, err)
	}
}
