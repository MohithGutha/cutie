package github

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

type fakeGH struct {
	mu       sync.Mutex
	metaN    int
	metaOIDs []string // head OID per meta call; last repeats
	handlers map[string]func(vars map[string]any) (string, error)
}

func (f *fakeGH) transport(_ context.Context, q string, vars map[string]any) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch q {
	case readinessMetaQuery:
		i := f.metaN
		f.metaN++
		if i >= len(f.metaOIDs) {
			i = len(f.metaOIDs) - 1
		}
		return json.RawMessage(`{"repository":{"pullRequest":{"id":"PR1","title":"T","url":"u","state":"OPEN","isDraft":false,"baseRefName":"main","headRefName":"f","headRefOid":"` + f.metaOIDs[i] + `","mergeable":"CONFLICTING","mergeStateStatus":"DIRTY","reviewDecision":"REVIEW_REQUIRED"}}}`), nil
	case readinessRequestsQuery:
		return f.run("req", vars)
	case readinessReviewsQuery:
		return f.run("rev", vars)
	case readinessThreadsQuery:
		return f.run("thr", vars)
	case readinessCommentsQuery:
		return f.run("com", vars)
	case readinessChecksQuery:
		return f.run("chk", vars)
	}
	return nil, errors.New("unknown query")
}

func (f *fakeGH) run(k string, vars map[string]any) (json.RawMessage, error) {
	s, err := f.handlers[k](vars)
	return json.RawMessage(s), err
}

func wrap(field, inner string) string {
	return `{"repository":{"pullRequest":{"` + field + `":` + inner + `}}}`
}

func cursor(vars map[string]any) string {
	s, _ := vars["after"].(string)
	return s
}

func newFake(oids ...string) *fakeGH {
	f := &fakeGH{metaOIDs: oids}
	f.handlers = map[string]func(map[string]any) (string, error){
		"req": func(v map[string]any) (string, error) {
			if cursor(v) == "" {
				return wrap("reviewRequests", `{"pageInfo":{"hasNextPage":true,"endCursor":"r1"},"nodes":[{"requestedReviewer":{"__typename":"User","login":"alice"}}]}`), nil
			}
			return wrap("reviewRequests", `{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[{"requestedReviewer":{"__typename":"Team","slug":"core","organization":{"login":"acme"}}},{"requestedReviewer":null}]}`), nil
		},
		"rev": func(map[string]any) (string, error) {
			return wrap("latestReviews", `{"pageInfo":{"hasNextPage":false},"nodes":[{"state":"APPROVED","submittedAt":"2026-01-01T00:00:00Z","author":{"login":"bob"},"commit":{"oid":"old"}},{"state":"CHANGES_REQUESTED","author":null,"commit":{"oid":"h1"}}]}`), nil
		},
		"thr": func(v map[string]any) (string, error) {
			if cursor(v) == "" {
				return wrap("reviewThreads", `{"pageInfo":{"hasNextPage":true,"endCursor":"t1"},"nodes":[{"id":"T1","isResolved":false,"isOutdated":false,"path":"a.go","line":10,"startLine":null,"originalLine":9,"resolvedBy":null,"comments":{"totalCount":3,"pageInfo":{"hasNextPage":true,"endCursor":"c1"},"nodes":[{"id":"C1","body":"one","createdAt":"2026-01-01T00:00:00Z","url":"cu1","author":{"login":"bob","__typename":"User"}}]}}]}`), nil
			}
			return wrap("reviewThreads", `{"pageInfo":{"hasNextPage":false},"nodes":[{"id":"T2","isResolved":true,"isOutdated":true,"path":"b.go","line":null,"originalLine":4,"resolvedBy":{"login":"carol"},"comments":{"totalCount":1,"pageInfo":{"hasNextPage":false},"nodes":[{"id":"C4","body":"bot","createdAt":"2026-01-01T00:00:00Z","url":"cu4","author":{"login":"ci[bot]","__typename":"Bot"}}]}}]}`), nil
		},
		"com": func(v map[string]any) (string, error) {
			switch cursor(v) {
			case "c1":
				return `{"node":{"comments":{"totalCount":3,"pageInfo":{"hasNextPage":true,"endCursor":"c2"},"nodes":[{"id":"C2","body":"two","createdAt":"2026-01-01T00:00:00Z","url":"cu2","author":{"login":"alice","__typename":"User"}}]}}}`, nil
			case "c2":
				return `{"node":{"comments":{"totalCount":3,"pageInfo":{"hasNextPage":false},"nodes":[{"id":"C3","body":"three","createdAt":"2026-01-01T00:00:00Z","url":"cu3","author":null}]}}}`, nil
			}
			return "", errors.New("bad cursor")
		},
		"chk": func(v map[string]any) (string, error) {
			if cursor(v) == "" {
				return wrap("commits", `{"nodes":[{"commit":{"oid":"h1","statusCheckRollup":{"state":"FAILURE","contexts":{"pageInfo":{"hasNextPage":true,"endCursor":"k1"},"nodes":[{"__typename":"CheckRun","name":"build","status":"COMPLETED","conclusion":"FAILURE","detailsUrl":"d","isRequired":true}]}}}}]}`), nil
			}
			return wrap("commits", `{"nodes":[{"commit":{"oid":"h1","statusCheckRollup":{"state":"FAILURE","contexts":{"pageInfo":{"hasNextPage":false},"nodes":[{"__typename":"StatusContext","context":"ci/x","state":"PENDING","description":"wait","targetUrl":"t","isRequired":false}]}}}}]}`), nil
		},
	}
	return f
}

func TestReadinessFetchPaginatesEverything(t *testing.T) {
	f := newFake("h1")
	r, err := NewReadinessFetcherWith(f.transport).Fetch(context.Background(), "acme/repo", 7)
	if err != nil {
		t.Fatal(err)
	}
	if r.Incomplete() {
		t.Fatalf("unexpected problems: %v", r.Problems())
	}
	if r.HeadOID != "h1" || r.Conflict != ConflictPresent || r.MergeState != "DIRTY" {
		t.Errorf("meta: %+v", r)
	}
	if len(r.Requests) != 3 || r.Requests[0].Name != "alice" || r.Requests[1].Name != "acme/core" || r.Requests[2].Kind != "unknown" {
		t.Errorf("requests: %+v", r.Requests)
	}
	if len(r.Reviews) != 2 || !r.Reviews[0].Stale || r.Reviews[1].Stale || r.Reviews[1].Login != "ghost" {
		t.Errorf("reviews: %+v", r.Reviews)
	}
	if len(r.Threads) != 2 {
		t.Fatalf("threads: %+v", r.Threads)
	}
	t1, t2 := r.Threads[0], r.Threads[1]
	if len(t1.Comments) != 3 || t1.Comments[2].ID != "C3" || t1.Comments[2].Author != "ghost" || !t1.CommentsComplete || t1.Line != 10 || t1.OriginalLine != 9 {
		t.Errorf("thread1: %+v", t1)
	}
	if !t2.Resolved || !t2.Outdated || t2.ResolvedBy != "carol" || !t2.Comments[0].Bot || t2.Line != 0 {
		t.Errorf("thread2: %+v", t2)
	}
	if len(r.Checks) != 2 || r.Checks[0].State != CheckFail || !r.Checks[0].Required || r.Checks[1].State != CheckPending || r.Checks[1].Kind != "StatusContext" {
		t.Errorf("checks: %+v", r.Checks)
	}
	if r.CheckRollup != "FAILURE" || r.ChecksHeadOID != "h1" {
		t.Errorf("rollup: %q %q", r.CheckRollup, r.ChecksHeadOID)
	}
}

func TestReadinessPartialFailuresKeepFetchedData(t *testing.T) {
	f := newFake("h1")
	f.handlers["thr"] = func(v map[string]any) (string, error) {
		if cursor(v) != "" {
			return "", errors.New("boom ghp_SECRET123 failed")
		}
		return newFake("h1").handlers["thr"](v)
	}
	f.handlers["com"] = func(v map[string]any) (string, error) {
		if cursor(v) == "c2" {
			return "", errors.New("comment page failed")
		}
		return newFake("h1").handlers["com"](v)
	}
	f.handlers["req"] = func(map[string]any) (string, error) { return "", errors.New("down") }
	r, err := NewReadinessFetcherWith(f.transport).Fetch(context.Background(), "acme/repo", 7)
	if err != nil {
		t.Fatal(err)
	}
	if r.ThreadsAvail.Complete || !r.ThreadsAvail.Loaded || len(r.Threads) != 1 {
		t.Errorf("threads avail: %+v %d", r.ThreadsAvail, len(r.Threads))
	}
	if strings.Contains(r.ThreadsAvail.Err, "SECRET") || !strings.Contains(r.ThreadsAvail.Err, "[redacted]") {
		t.Errorf("secret leaked: %q", r.ThreadsAvail.Err)
	}
	if th := r.Threads[0]; th.CommentsComplete || len(th.Comments) != 2 || th.CommentsErr == "" {
		t.Errorf("thread comments: %+v", th)
	}
	if r.ReviewersAvail.Complete || len(r.Reviews) != 2 || len(r.Requests) != 0 {
		t.Errorf("reviewers: %+v", r.ReviewersAvail)
	}
	if !r.ChecksAvail.Complete || !r.Meta.Complete {
		t.Errorf("healthy sections flagged: %+v %+v", r.ChecksAvail, r.Meta)
	}
}

func TestReadinessHeadChangeMarksIncomplete(t *testing.T) {
	f := newFake("h1", "h2")
	r, err := NewReadinessFetcherWith(f.transport).Fetch(context.Background(), "acme/repo", 7)
	if err != nil {
		t.Fatal(err)
	}
	for name, a := range map[string]Availability{"meta": r.Meta, "rev": r.ReviewersAvail, "thr": r.ThreadsAvail, "chk": r.ChecksAvail} {
		if a.Complete || !strings.Contains(a.Err, "head commit changed") {
			t.Errorf("%s: %+v", name, a)
		}
	}
}

func TestReadinessChecksFromOtherCommitMarksIncomplete(t *testing.T) {
	f := newFake("h9")
	r, _ := NewReadinessFetcherWith(f.transport).Fetch(context.Background(), "acme/repo", 7)
	if r.ChecksAvail.Complete || !strings.Contains(r.ChecksAvail.Err, "checks belong to commit") {
		t.Errorf("%+v", r.ChecksAvail)
	}
}

func TestReadinessMetaFailureAndNoChecks(t *testing.T) {
	f := newFake("h1")
	f.handlers["chk"] = func(map[string]any) (string, error) {
		return wrap("commits", `{"nodes":[{"commit":{"oid":"h1","statusCheckRollup":null}}]}`), nil
	}
	r, _ := NewReadinessFetcherWith(f.transport).Fetch(context.Background(), "acme/repo", 7)
	if !r.ChecksAvail.Complete || len(r.Checks) != 0 || r.CheckRollup != "" {
		t.Errorf("no-rollup: %+v", r)
	}
	tr := func(ctx context.Context, q string, v map[string]any) (json.RawMessage, error) {
		if q == readinessMetaQuery {
			return nil, errors.New("meta down")
		}
		return f.transport(ctx, q, v)
	}
	r, _ = NewReadinessFetcherWith(tr).Fetch(context.Background(), "acme/repo", 7)
	if r.Meta.Loaded || r.Meta.Complete || r.Conflict != ConflictUnknown {
		t.Errorf("meta: %+v", r.Meta)
	}
}

func TestReadinessBadInputAndStuckCursor(t *testing.T) {
	if _, err := NewReadinessFetcherWith(nil).Fetch(context.Background(), "norepo", 1); err == nil {
		t.Error("want error for bad repo")
	}
	f := newFake("h1")
	f.handlers["rev"] = func(map[string]any) (string, error) {
		return wrap("latestReviews", `{"pageInfo":{"hasNextPage":true,"endCursor":""},"nodes":[]}`), nil
	}
	r, _ := NewReadinessFetcherWith(f.transport).Fetch(context.Background(), "acme/repo", 7)
	if r.ReviewersAvail.Complete || !strings.Contains(r.ReviewersAvail.Err, "cursor") {
		t.Errorf("%+v", r.ReviewersAvail)
	}
}
