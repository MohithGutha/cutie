package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// CommandRunner runs an external command and returns its stdout. Implementations
// must not use a shell. On failure the returned error should carry stderr text.
type CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// ExecRunner is the default CommandRunner: it execs the binary directly (no shell),
// relying on gh's own stored authentication. No token is read or passed by Cutie.
func ExecRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return stdout.Bytes(), fmt.Errorf("%w: %s", err, msg)
		}
		return stdout.Bytes(), err
	}
	return stdout.Bytes(), nil
}

// Sentinel errors, matchable with errors.Is. Returned errors wrap them with detail.
var (
	ErrInvalidApproval = errors.New("invalid approval request")
	ErrStaleHead       = errors.New("pull request head changed since it was reviewed")
	ErrNotOpen         = errors.New("pull request is not open")
	ErrDraft           = errors.New("pull request is a draft")
	ErrSelfApproval    = errors.New("cannot approve your own pull request")
)

// ApprovalRequest identifies the exact PR revision the user confirmed.
type ApprovalRequest struct {
	Owner       string
	Repo        string
	Number      int
	ExpectedSHA string // head commit SHA shown to the user at confirmation time
}

// ApprovalResult describes the submitted review.
type ApprovalResult struct {
	ReviewID int64
	State    string // GitHub review state, e.g. APPROVED
	CommitID string // head SHA the review is pinned to
	Reviewer string // authenticated login
	HTMLURL  string
}

// Approver approves PRs through the gh CLI.
type Approver struct {
	Run CommandRunner // nil → ExecRunner
}

// NewApprover returns an Approver using the real gh binary.
func NewApprover() *Approver { return &Approver{Run: ExecRunner} }

var (
	ownerRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	repoRe  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	shaRe   = regexp.MustCompile(`^[0-9a-fA-F]{40}([0-9a-fA-F]{24})?$`)
)

func (r ApprovalRequest) validate() error {
	switch {
	case !ownerRe.MatchString(r.Owner):
		return fmt.Errorf("%w: bad owner %q", ErrInvalidApproval, r.Owner)
	case !repoRe.MatchString(r.Repo) || r.Repo == "." || r.Repo == "..":
		return fmt.Errorf("%w: bad repo %q", ErrInvalidApproval, r.Repo)
	case r.Number <= 0:
		return fmt.Errorf("%w: bad PR number %d", ErrInvalidApproval, r.Number)
	case !shaRe.MatchString(r.ExpectedSHA):
		return fmt.Errorf("%w: expected head SHA must be a full commit SHA", ErrInvalidApproval)
	}
	return nil
}

func (a *Approver) run(ctx context.Context, args ...string) ([]byte, error) {
	run := a.Run
	if run == nil {
		run = ExecRunner
	}
	return run(ctx, "gh", args...)
}

// Approve re-reads the PR live and, only if it is open, not a draft, not authored
// by the authenticated user, and still at ExpectedSHA, submits an APPROVE review
// pinned to that SHA. GitHub itself rejects a commit_id that is not part of the PR.
func (a *Approver) Approve(ctx context.Context, req ApprovalRequest) (ApprovalResult, error) {
	if err := req.validate(); err != nil {
		return ApprovalResult{}, err
	}
	sha := strings.ToLower(req.ExpectedSHA)
	prPath := fmt.Sprintf("repos/%s/%s/pulls/%d", req.Owner, req.Repo, req.Number)
	label := fmt.Sprintf("%s/%s#%d", req.Owner, req.Repo, req.Number)

	out, err := a.run(ctx, "api", "--method", "GET", "user")
	if err != nil {
		return ApprovalResult{}, fmt.Errorf("reading authenticated GitHub user: %w", err)
	}
	var me struct {
		Login string `json:"login"`
	}
	if err := json.Unmarshal(out, &me); err != nil || me.Login == "" {
		return ApprovalResult{}, errors.New("reading authenticated GitHub user: unexpected response")
	}

	out, err = a.run(ctx, "api", "--method", "GET", prPath)
	if err != nil {
		return ApprovalResult{}, fmt.Errorf("reading %s: %w", label, err)
	}
	var pr struct {
		State  string `json:"state"`
		Draft  *bool  `json:"draft"`
		Merged bool   `json:"merged"`
		User   struct {
			Login string `json:"login"`
		} `json:"user"`
		Head struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	if err := json.Unmarshal(out, &pr); err != nil || pr.Head.SHA == "" || pr.User.Login == "" || pr.Draft == nil || (pr.State != "open" && pr.State != "closed") {
		return ApprovalResult{}, fmt.Errorf("reading %s: unexpected response", label)
	}
	switch {
	case pr.Merged || pr.State != "open":
		return ApprovalResult{}, fmt.Errorf("%w: %s is %s", ErrNotOpen, label, map[bool]string{true: "merged", false: "closed"}[pr.Merged])
	case *pr.Draft:
		return ApprovalResult{}, fmt.Errorf("%w: %s", ErrDraft, label)
	case strings.EqualFold(pr.User.Login, me.Login):
		return ApprovalResult{}, fmt.Errorf("%w: %s is authored by %s", ErrSelfApproval, label, me.Login)
	case !strings.EqualFold(pr.Head.SHA, sha):
		return ApprovalResult{}, fmt.Errorf("%w: %s is now at %s, confirmed %s", ErrStaleHead, label, short(pr.Head.SHA), short(sha))
	}

	out, err = a.run(ctx, "api", "--method", "POST", prPath+"/reviews",
		"-f", "event=APPROVE", "-f", "commit_id="+sha)
	if err != nil {
		return ApprovalResult{}, fmt.Errorf("submitting approval for %s: %w", label, err)
	}
	var rv struct {
		ID       int64  `json:"id"`
		State    string `json:"state"`
		CommitID string `json:"commit_id"`
		HTMLURL  string `json:"html_url"`
	}
	if err := json.Unmarshal(out, &rv); err != nil {
		return ApprovalResult{}, fmt.Errorf("approval for %s submitted but response unreadable: %w", label, err)
	}
	if rv.State != "APPROVED" {
		return ApprovalResult{}, fmt.Errorf("approval for %s returned review state %q", label, rv.State)
	}
	if rv.CommitID == "" || !strings.EqualFold(rv.CommitID, sha) {
		return ApprovalResult{}, fmt.Errorf("approval for %s was submitted but GitHub did not confirm the requested commit %s", label, short(sha))
	}
	return ApprovalResult{ReviewID: rv.ID, State: rv.State, CommitID: rv.CommitID, Reviewer: me.Login, HTMLURL: rv.HTMLURL}, nil
}

func short(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}
