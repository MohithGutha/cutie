package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Transport runs one GraphQL query and returns its `.data`. Variables are string or int.
// Injectable so readiness fetching is testable without GitHub.
type Transport func(ctx context.Context, query string, vars map[string]any) (json.RawMessage, error)

// GHTransport runs queries through the gh CLI's own authentication.
func GHTransport() Transport {
	return func(ctx context.Context, query string, vars map[string]any) (json.RawMessage, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		args := []string{"api", "graphql", "-f", "query=" + query}
		for k, v := range vars {
			switch x := v.(type) {
			case int:
				args = append(args, "-F", fmt.Sprintf("%s=%d", k, x))
			default:
				args = append(args, "-f", fmt.Sprintf("%s=%v", k, x))
			}
		}
		out, err := ExecRunner(ctx, "gh", args...)
		var resp struct {
			Data   json.RawMessage `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		if json.Unmarshal(out, &resp) == nil && len(resp.Errors) > 0 {
			return nil, fmt.Errorf("GitHub: %s", resp.Errors[0].Message)
		}
		if err != nil {
			return nil, err
		}
		if len(resp.Data) == 0 || string(resp.Data) == "null" {
			return nil, errors.New("GitHub: response without data")
		}
		return resp.Data, nil
	}
}

// Availability says whether a section of the snapshot could be read. When Complete is
// false the section holds only what was fetched before Err happened.
type Availability struct {
	Loaded   bool
	Complete bool
	Err      string
}

// ConflictState is the merge-conflict verdict GitHub exposes.
type ConflictState int

const (
	ConflictUnknown ConflictState = iota // GitHub has not computed it yet, or it could not be read
	ConflictNone
	ConflictPresent
)

type ReviewRequest struct {
	Kind  string // user, team, mannequin, unknown
	Name  string // login, or org/slug for teams
	Login string
	Slug  string
}

type ReviewerState struct {
	Login       string
	State       string // APPROVED, CHANGES_REQUESTED, COMMENTED, DISMISSED, PENDING
	SubmittedAt time.Time
	CommitOID   string
	Stale       bool // reviewed a commit other than the current head
}

type ReviewComment struct {
	ID        string
	Author    string
	Bot       bool
	Body      string
	CreatedAt time.Time
	URL       string
}

type ReviewThread struct {
	ID               string
	Resolved         bool
	Outdated         bool
	Path             string
	Line             int
	StartLine        int
	OriginalLine     int
	ResolvedBy       string
	TotalComments    int
	Comments         []ReviewComment
	CommentsComplete bool
	CommentsErr      string
}

type CheckContext struct {
	Kind        string // CheckRun or StatusContext
	Name        string
	Status      string // CheckRun status
	Conclusion  string // CheckRun conclusion
	Description string
	URL         string
	State       CheckState
	Required    bool
}

// Readiness is the independently fetched state of one pull request.
type Readiness struct {
	Repo      string
	Number    int
	FetchedAt time.Time

	ID, Title, URL, State, BaseRef, HeadRef string
	Draft                                   bool
	HeadOID                                 string
	Mergeable                               string // MERGEABLE, CONFLICTING, UNKNOWN
	MergeState                              string // mergeStateStatus: CLEAN, DIRTY, BLOCKED, BEHIND, ...
	Conflict                                ConflictState
	ReviewDecision                          string

	Requests      []ReviewRequest
	Reviews       []ReviewerState
	Threads       []ReviewThread
	Checks        []CheckContext
	CheckRollup   string // overall rollup state of the head commit; empty when none
	ChecksHeadOID string // commit the checks were read from

	Meta           Availability
	ReviewersAvail Availability
	ThreadsAvail   Availability
	ChecksAvail    Availability
}

// Problems lists every section that is missing or partial.
func (r Readiness) Problems() []string {
	var out []string
	for _, s := range []struct {
		n string
		a Availability
	}{{"details", r.Meta}, {"reviewers", r.ReviewersAvail}, {"threads", r.ThreadsAvail}, {"checks", r.ChecksAvail}} {
		if !s.a.Complete {
			out = append(out, s.n+": "+s.a.Err)
		}
	}
	for _, t := range r.Threads {
		if !t.CommentsComplete {
			out = append(out, "thread comments: "+t.CommentsErr)
		}
	}
	return out
}

// Incomplete reports whether anything is missing or partial.
func (r Readiness) Incomplete() bool { return len(r.Problems()) > 0 }

// ReadinessFetcher reads one PR's readiness; safe for concurrent use.
type ReadinessFetcher struct{ transport Transport }

func NewReadinessFetcher() *ReadinessFetcher { return &ReadinessFetcher{GHTransport()} }

func NewReadinessFetcherWith(t Transport) *ReadinessFetcher { return &ReadinessFetcher{t} }

const maxPages = 100

const readinessMetaQuery = `query($owner:String!,$name:String!,$number:Int!){repository(owner:$owner,name:$name){pullRequest(number:$number){
id title url state isDraft baseRefName headRefName headRefOid mergeable mergeStateStatus reviewDecision}}}`

const readinessRequestsQuery = `query($owner:String!,$name:String!,$number:Int!,$after:String){repository(owner:$owner,name:$name){pullRequest(number:$number){
reviewRequests(first:100,after:$after){pageInfo{hasNextPage endCursor} nodes{requestedReviewer{__typename
... on User{login} ... on Bot{login} ... on Mannequin{login} ... on Team{slug organization{login}} ... on EnterpriseTeam{slug name}}}}}}}`

const readinessReviewsQuery = `query($owner:String!,$name:String!,$number:Int!,$after:String){repository(owner:$owner,name:$name){pullRequest(number:$number){
latestReviews(first:100,after:$after){pageInfo{hasNextPage endCursor} nodes{state submittedAt author{login} commit{oid}}}}}}`

const readinessThreadsQuery = `query($owner:String!,$name:String!,$number:Int!,$after:String){repository(owner:$owner,name:$name){pullRequest(number:$number){
reviewThreads(first:50,after:$after){pageInfo{hasNextPage endCursor} nodes{id isResolved isOutdated path line startLine originalLine resolvedBy{login}
comments(first:100){totalCount pageInfo{hasNextPage endCursor} nodes{id body createdAt url author{login __typename}}}}}}}}`

const readinessCommentsQuery = `query($id:ID!,$after:String){node(id:$id){... on PullRequestReviewThread{
comments(first:100,after:$after){totalCount pageInfo{hasNextPage endCursor} nodes{id body createdAt url author{login __typename}}}}}}`

const readinessChecksQuery = `query($owner:String!,$name:String!,$number:Int!,$after:String){repository(owner:$owner,name:$name){pullRequest(number:$number){
commits(last:1){nodes{commit{oid statusCheckRollup{state contexts(first:100,after:$after){pageInfo{hasNextPage endCursor} nodes{__typename
... on CheckRun{name status conclusion detailsUrl isRequired(pullRequestNumber:$number)}
... on StatusContext{context state description targetUrl isRequired(pullRequestNumber:$number)}}}}}}}}}}`

type pageInfo struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

var secretRe = regexp.MustCompile(`(gh[pousr]_[A-Za-z0-9]+|github_pat_[A-Za-z0-9_]+|(?i:bearer|token)\s+[A-Za-z0-9._\-]+)`)

// safeErr makes an error fit for display: tokens redacted, length bounded.
func safeErr(err error) string {
	s := strings.Join(strings.Fields(secretRe.ReplaceAllString(err.Error(), "[redacted]")), " ")
	if r := []rune(s); len(r) > 300 {
		s = string(r[:300]) + "…"
	}
	return s
}

// paginate follows a connection to its end. On error it returns what it has so far.
func paginate[T any](page func(after string) ([]T, pageInfo, error)) ([]T, error) {
	var all []T
	after := ""
	for i := 0; ; i++ {
		if i >= maxPages {
			return all, fmt.Errorf("more than %d pages", maxPages)
		}
		items, pi, err := page(after)
		all = append(all, items...)
		if err != nil {
			return all, err
		}
		if !pi.HasNextPage {
			return all, nil
		}
		if pi.EndCursor == "" || pi.EndCursor == after {
			return all, errors.New("pagination cursor did not advance")
		}
		after = pi.EndCursor
	}
}

// Fetch reads everything about one PR. The error is only for invalid input or a cancelled
// context; per-section failures are reported in the Readiness Availability fields.
func (f *ReadinessFetcher) Fetch(ctx context.Context, repo string, number int) (Readiness, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") || number <= 0 {
		return Readiness{}, fmt.Errorf("invalid pull request %q #%d", repo, number)
	}
	r := Readiness{Repo: repo, Number: number}
	base := func(after string) map[string]any {
		v := map[string]any{"owner": owner, "name": name, "number": number}
		if after != "" {
			v["after"] = after
		}
		return v
	}
	var wg sync.WaitGroup
	run := func(fn func()) {
		wg.Add(1)
		go func() { defer wg.Done(); fn() }()
	}
	run(func() { f.fetchMeta(ctx, &r, base("")) })
	var reqs []ReviewRequest
	var revs []ReviewerState
	var reqErr, revErr error
	run(func() { reqs, reqErr = f.fetchRequests(ctx, base) })
	run(func() { revs, revErr = f.fetchReviews(ctx, base) })
	run(func() { f.fetchThreads(ctx, &r, base) })
	run(func() { f.fetchChecks(ctx, &r, base) })
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return r, err
	}

	r.Requests, r.Reviews = reqs, revs
	r.ReviewersAvail = Availability{Loaded: true, Complete: true}
	if reqErr != nil || revErr != nil {
		var msgs []string
		if reqErr != nil {
			msgs = append(msgs, "review requests: "+safeErr(reqErr))
		}
		if revErr != nil {
			msgs = append(msgs, "reviews: "+safeErr(revErr))
		}
		r.ReviewersAvail = Availability{Loaded: len(reqs)+len(revs) > 0, Err: strings.Join(msgs, "; ")}
	}
	for i := range r.Reviews {
		r.Reviews[i].Stale = r.HeadOID != "" && r.Reviews[i].CommitOID != "" && r.Reviews[i].CommitOID != r.HeadOID
	}
	if r.ChecksHeadOID != "" && r.HeadOID != "" && r.ChecksHeadOID != r.HeadOID {
		markInconsistent(&r, "checks belong to commit "+short(r.ChecksHeadOID)+", details to "+short(r.HeadOID)+"; refresh")
	}
	// Re-read the head: if it moved, sections may describe different commits.
	var again Readiness
	f.fetchMeta(ctx, &again, base(""))
	if err := ctx.Err(); err != nil {
		return r, err
	}
	if msg := ""; !again.Meta.Loaded {
		msg = "could not confirm the head commit stayed the same: " + again.Meta.Err
		markInconsistent(&r, msg)
	} else if r.Meta.Loaded && again.HeadOID != r.HeadOID {
		markInconsistent(&r, "head commit changed during fetch ("+short(r.HeadOID)+" → "+short(again.HeadOID)+"); refresh")
	}
	r.FetchedAt = time.Now()
	return r, nil
}

// markInconsistent flags every section as not a coherent snapshot of one head.
func markInconsistent(r *Readiness, msg string) {
	for _, a := range []*Availability{&r.Meta, &r.ReviewersAvail, &r.ThreadsAvail, &r.ChecksAvail} {
		a.Complete = false
		if a.Err == "" {
			a.Err = msg
		} else {
			a.Err += "; " + msg
		}
	}
}

func (f *ReadinessFetcher) query(ctx context.Context, out any, q string, vars map[string]any) error {
	raw, err := f.transport(ctx, q, vars)
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return errors.New("empty response")
	}
	return json.Unmarshal(raw, out)
}

func (f *ReadinessFetcher) fetchMeta(ctx context.Context, r *Readiness, vars map[string]any) {
	var d struct {
		Repository struct {
			PullRequest *struct {
				ID             string `json:"id"`
				Title          string `json:"title"`
				URL            string `json:"url"`
				State          string `json:"state"`
				IsDraft        bool   `json:"isDraft"`
				BaseRefName    string `json:"baseRefName"`
				HeadRefName    string `json:"headRefName"`
				HeadRefOid     string `json:"headRefOid"`
				Mergeable      string `json:"mergeable"`
				MergeState     string `json:"mergeStateStatus"`
				ReviewDecision string `json:"reviewDecision"`
			} `json:"pullRequest"`
		} `json:"repository"`
	}
	if err := f.query(ctx, &d, readinessMetaQuery, vars); err != nil {
		r.Meta = Availability{Err: safeErr(err)}
		r.Conflict = ConflictUnknown
		return
	}
	p := d.Repository.PullRequest
	if p == nil {
		r.Meta = Availability{Err: "pull request not found or not accessible"}
		return
	}
	r.ID, r.Title, r.URL, r.State, r.Draft = p.ID, p.Title, p.URL, p.State, p.IsDraft
	r.BaseRef, r.HeadRef, r.HeadOID = p.BaseRefName, p.HeadRefName, p.HeadRefOid
	r.Mergeable, r.MergeState, r.ReviewDecision = p.Mergeable, p.MergeState, p.ReviewDecision
	switch p.Mergeable {
	case "MERGEABLE":
		r.Conflict = ConflictNone
	case "CONFLICTING":
		r.Conflict = ConflictPresent
	default:
		r.Conflict = ConflictUnknown
	}
	r.Meta = Availability{Loaded: true, Complete: true}
	if p.Mergeable == "UNKNOWN" || p.Mergeable == "" {
		// GitHub computes mergeability lazily; the data is real but not yet decided.
		r.Meta.Err = "mergeability not yet computed by GitHub"
	}
}

func (f *ReadinessFetcher) fetchRequests(ctx context.Context, base func(string) map[string]any) ([]ReviewRequest, error) {
	return paginate(func(after string) ([]ReviewRequest, pageInfo, error) {
		var d struct {
			Repository struct {
				PullRequest *struct {
					ReviewRequests struct {
						PageInfo pageInfo `json:"pageInfo"`
						Nodes    []struct {
							Reviewer *struct {
								Typename string `json:"__typename"`
								Login    string `json:"login"`
								Slug     string `json:"slug"`
								Name     string `json:"name"`
								Org      *struct {
									Login string `json:"login"`
								} `json:"organization"`
							} `json:"requestedReviewer"`
						} `json:"nodes"`
					} `json:"reviewRequests"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		if err := f.query(ctx, &d, readinessRequestsQuery, base(after)); err != nil {
			return nil, pageInfo{}, err
		}
		p := d.Repository.PullRequest
		if p == nil {
			return nil, pageInfo{}, errors.New("pull request not found or not accessible")
		}
		var out []ReviewRequest
		for _, n := range p.ReviewRequests.Nodes {
			rv := n.Reviewer
			if rv == nil {
				out = append(out, ReviewRequest{Kind: "unknown", Name: "(unavailable reviewer)"})
				continue
			}
			switch rv.Typename {
			case "User":
				out = append(out, ReviewRequest{Kind: "user", Name: rv.Login, Login: rv.Login})
			case "Bot":
				out = append(out, ReviewRequest{Kind: "bot", Name: rv.Login, Login: rv.Login})
			case "Mannequin":
				out = append(out, ReviewRequest{Kind: "mannequin", Name: rv.Login, Login: rv.Login})
			case "Team":
				n := rv.Slug
				if rv.Org != nil {
					n = rv.Org.Login + "/" + rv.Slug
				}
				out = append(out, ReviewRequest{Kind: "team", Name: n, Slug: rv.Slug})
			case "EnterpriseTeam":
				out = append(out, ReviewRequest{Kind: "enterprise team", Name: rv.Name, Slug: rv.Slug})
			default:
				out = append(out, ReviewRequest{Kind: "unknown", Name: rv.Typename})
			}
		}
		return out, p.ReviewRequests.PageInfo, nil
	})
}

func (f *ReadinessFetcher) fetchReviews(ctx context.Context, base func(string) map[string]any) ([]ReviewerState, error) {
	return paginate(func(after string) ([]ReviewerState, pageInfo, error) {
		var d struct {
			Repository struct {
				PullRequest *struct {
					LatestReviews struct {
						PageInfo pageInfo `json:"pageInfo"`
						Nodes    []struct {
							State       string    `json:"state"`
							SubmittedAt time.Time `json:"submittedAt"`
							Author      *struct {
								Login string `json:"login"`
							} `json:"author"`
							Commit *struct {
								OID string `json:"oid"`
							} `json:"commit"`
						} `json:"nodes"`
					} `json:"latestReviews"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		if err := f.query(ctx, &d, readinessReviewsQuery, base(after)); err != nil {
			return nil, pageInfo{}, err
		}
		p := d.Repository.PullRequest
		if p == nil {
			return nil, pageInfo{}, errors.New("pull request not found or not accessible")
		}
		var out []ReviewerState
		for _, n := range p.LatestReviews.Nodes {
			s := ReviewerState{Login: "ghost", State: n.State, SubmittedAt: n.SubmittedAt}
			if n.Author != nil {
				s.Login = n.Author.Login
			}
			if n.Commit != nil {
				s.CommitOID = n.Commit.OID
			}
			out = append(out, s)
		}
		return out, p.LatestReviews.PageInfo, nil
	})
}

type rawComment struct {
	ID        string    `json:"id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	URL       string    `json:"url"`
	Author    *actor    `json:"author"`
}

func (c rawComment) convert() ReviewComment {
	out := ReviewComment{ID: c.ID, Author: "ghost", Body: c.Body, CreatedAt: c.CreatedAt, URL: c.URL}
	if c.Author != nil {
		out.Author = c.Author.Login
		out.Bot = !c.Author.human()
	}
	return out
}

type rawComments struct {
	TotalCount int          `json:"totalCount"`
	PageInfo   pageInfo     `json:"pageInfo"`
	Nodes      []rawComment `json:"nodes"`
}

func (f *ReadinessFetcher) fetchThreads(ctx context.Context, r *Readiness, base func(string) map[string]any) {
	type rawThread struct {
		ID           string `json:"id"`
		IsResolved   bool   `json:"isResolved"`
		IsOutdated   bool   `json:"isOutdated"`
		Path         string `json:"path"`
		Line         *int   `json:"line"`
		StartLine    *int   `json:"startLine"`
		OriginalLine *int   `json:"originalLine"`
		ResolvedBy   *struct {
			Login string `json:"login"`
		} `json:"resolvedBy"`
		Comments rawComments `json:"comments"`
	}
	raws, err := paginate(func(after string) ([]rawThread, pageInfo, error) {
		var d struct {
			Repository struct {
				PullRequest *struct {
					ReviewThreads struct {
						PageInfo pageInfo    `json:"pageInfo"`
						Nodes    []rawThread `json:"nodes"`
					} `json:"reviewThreads"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		if err := f.query(ctx, &d, readinessThreadsQuery, base(after)); err != nil {
			return nil, pageInfo{}, err
		}
		p := d.Repository.PullRequest
		if p == nil {
			return nil, pageInfo{}, errors.New("pull request not found or not accessible")
		}
		return p.ReviewThreads.Nodes, p.ReviewThreads.PageInfo, nil
	})
	deref := func(p *int) int {
		if p == nil {
			return 0
		}
		return *p
	}
	threads := make([]ReviewThread, len(raws))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, t := range raws {
		th := ReviewThread{
			ID: t.ID, Resolved: t.IsResolved, Outdated: t.IsOutdated, Path: t.Path,
			Line: deref(t.Line), StartLine: deref(t.StartLine), OriginalLine: deref(t.OriginalLine),
			TotalComments: t.Comments.TotalCount, CommentsComplete: true,
		}
		if t.ResolvedBy != nil {
			th.ResolvedBy = t.ResolvedBy.Login
		}
		for _, c := range t.Comments.Nodes {
			th.Comments = append(th.Comments, c.convert())
		}
		threads[i] = th
		if t.Comments.PageInfo.HasNextPage {
			wg.Add(1)
			go func() {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-ctx.Done():
					threads[i].CommentsComplete = false
					threads[i].CommentsErr = ctx.Err().Error()
					return
				}
				th := &threads[i]
				first := t.Comments.PageInfo
				rest, err := paginate(func(after string) ([]rawComment, pageInfo, error) {
					if after == "" { // continue after the page already received
						after = first.EndCursor
						if after == "" {
							return nil, pageInfo{}, errors.New("missing comment cursor")
						}
					}
					var d struct {
						Node *struct {
							Comments rawComments `json:"comments"`
						} `json:"node"`
					}
					if err := f.query(ctx, &d, readinessCommentsQuery, map[string]any{"id": t.ID, "after": after}); err != nil {
						return nil, pageInfo{}, err
					}
					if d.Node == nil {
						return nil, pageInfo{}, errors.New("thread not found")
					}
					return d.Node.Comments.Nodes, d.Node.Comments.PageInfo, nil
				})
				for _, c := range rest {
					th.Comments = append(th.Comments, c.convert())
				}
				if err != nil {
					th.CommentsComplete = false
					th.CommentsErr = safeErr(err)
				}
			}()
		}
	}
	wg.Wait()
	r.Threads = threads
	r.ThreadsAvail = Availability{Loaded: err == nil || len(threads) > 0, Complete: err == nil}
	if err != nil {
		r.ThreadsAvail.Err = safeErr(err)
	}
}

func (f *ReadinessFetcher) fetchChecks(ctx context.Context, r *Readiness, base func(string) map[string]any) {
	var rollup, headOID string
	var noRollup bool
	checks, err := paginate(func(after string) ([]CheckContext, pageInfo, error) {
		var d struct {
			Repository struct {
				PullRequest *struct {
					Commits struct {
						Nodes []struct {
							Commit struct {
								OID               string `json:"oid"`
								StatusCheckRollup *struct {
									State    string `json:"state"`
									Contexts struct {
										PageInfo pageInfo `json:"pageInfo"`
										Nodes    []struct {
											Typename    string `json:"__typename"`
											Name        string `json:"name"`
											Status      string `json:"status"`
											Conclusion  string `json:"conclusion"`
											DetailsURL  string `json:"detailsUrl"`
											Context     string `json:"context"`
											State       string `json:"state"`
											Description string `json:"description"`
											TargetURL   string `json:"targetUrl"`
											IsRequired  bool   `json:"isRequired"`
										} `json:"nodes"`
									} `json:"contexts"`
								} `json:"statusCheckRollup"`
							} `json:"commit"`
						} `json:"nodes"`
					} `json:"commits"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		if err := f.query(ctx, &d, readinessChecksQuery, base(after)); err != nil {
			return nil, pageInfo{}, err
		}
		p := d.Repository.PullRequest
		if p == nil {
			return nil, pageInfo{}, errors.New("pull request not found or not accessible")
		}
		if len(p.Commits.Nodes) == 0 {
			return nil, pageInfo{}, errors.New("head commit not returned")
		}
		c := p.Commits.Nodes[0].Commit
		if headOID != "" && c.OID != headOID {
			return nil, pageInfo{}, errors.New("head commit changed while reading checks")
		}
		headOID = c.OID
		if c.StatusCheckRollup == nil {
			noRollup = true
			return nil, pageInfo{}, nil
		}
		rollup = c.StatusCheckRollup.State
		var out []CheckContext
		for _, n := range c.StatusCheckRollup.Contexts.Nodes {
			cc := CheckContext{Kind: n.Typename, Required: n.IsRequired}
			if n.Typename == "StatusContext" {
				cc.Name, cc.Description, cc.URL = n.Context, n.Description, n.TargetURL
				cc.Status, cc.Conclusion = n.State, n.State
			} else {
				cc.Name, cc.URL, cc.Status, cc.Conclusion = n.Name, n.DetailsURL, n.Status, n.Conclusion
			}
			cc.State = checkState(n.Typename, n.Status, n.Conclusion, n.State)
			out = append(out, cc)
		}
		return out, c.StatusCheckRollup.Contexts.PageInfo, nil
	})
	r.Checks = checks
	if !noRollup {
		r.CheckRollup = rollup
	}
	r.ChecksAvail = Availability{Loaded: err == nil || len(checks) > 0, Complete: err == nil}
	if err != nil {
		r.ChecksAvail.Err = safeErr(err)
	}
	r.ChecksHeadOID = headOID
}
