package github

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const (
	shaA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	shaB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

type fakeApprovalGH struct {
	user, pr, review string
	reviewErr        error
	calls            [][]string
}

func (f *fakeApprovalGH) run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	joined := strings.Join(args, " ")
	switch {
	case strings.Contains(joined, "POST"):
		return []byte(f.review), f.reviewErr
	case args[len(args)-1] == "user":
		return []byte(f.user), nil
	default:
		return []byte(f.pr), nil
	}
}

func (f *fakeApprovalGH) posted() bool {
	for _, c := range f.calls {
		if strings.Contains(strings.Join(c, " "), "POST") {
			return true
		}
	}
	return false
}

func prJSON(state string, draft bool, author, sha string) string {
	d := "false"
	if draft {
		d = "true"
	}
	return `{"state":"` + state + `","draft":` + d + `,"merged":false,"user":{"login":"` + author + `"},"head":{"sha":"` + sha + `"}}`
}

func req() ApprovalRequest {
	return ApprovalRequest{Owner: "acme", Repo: "widgets", Number: 7, ExpectedSHA: shaA}
}

func TestApproveSuccess(t *testing.T) {
	f := &fakeApprovalGH{
		user:   `{"login":"me"}`,
		pr:     prJSON("open", false, "them", shaA),
		review: `{"id":9,"state":"APPROVED","commit_id":"` + shaA + `","html_url":"u"}`,
	}
	res, err := (&Approver{Run: f.run}).Approve(context.Background(), req())
	if err != nil {
		t.Fatal(err)
	}
	if res.ReviewID != 9 || res.CommitID != shaA || res.Reviewer != "me" {
		t.Fatalf("bad result %+v", res)
	}
	last := strings.Join(f.calls[len(f.calls)-1], " ")
	want := "gh api --method POST repos/acme/widgets/pulls/7/reviews -f event=APPROVE -f commit_id=" + shaA
	if last != want {
		t.Fatalf("got %q want %q", last, want)
	}
}

func TestApproveRefusals(t *testing.T) {
	cases := []struct {
		name string
		pr   string
		want error
	}{
		{"stale", prJSON("open", false, "them", shaB), ErrStaleHead},
		{"closed", prJSON("closed", false, "them", shaA), ErrNotOpen},
		{"merged", `{"state":"closed","draft":false,"merged":true,"user":{"login":"them"},"head":{"sha":"` + shaA + `"}}`, ErrNotOpen},
		{"draft", prJSON("open", true, "them", shaA), ErrDraft},
		{"self", prJSON("open", false, "ME", shaA), ErrSelfApproval},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeApprovalGH{user: `{"login":"me"}`, pr: c.pr}
			_, err := (&Approver{Run: f.run}).Approve(context.Background(), req())
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v want %v", err, c.want)
			}
			if f.posted() {
				t.Fatal("write issued despite refusal")
			}
		})
	}
}

func TestApproveValidation(t *testing.T) {
	bad := []ApprovalRequest{
		{Owner: "-x/../y", Repo: "r", Number: 1, ExpectedSHA: shaA},
		{Owner: "o", Repo: "..", Number: 1, ExpectedSHA: shaA},
		{Owner: "o", Repo: "r/x", Number: 1, ExpectedSHA: shaA},
		{Owner: "o", Repo: "r", Number: 0, ExpectedSHA: shaA},
		{Owner: "o", Repo: "r", Number: 1, ExpectedSHA: "abc"},
		{Owner: "o", Repo: "r", Number: 1, ExpectedSHA: shaA + "x"},
	}
	for _, r := range bad {
		f := &fakeApprovalGH{}
		_, err := (&Approver{Run: f.run}).Approve(context.Background(), r)
		if !errors.Is(err, ErrInvalidApproval) {
			t.Errorf("%+v: got %v", r, err)
		}
		if len(f.calls) != 0 {
			t.Errorf("%+v: command ran", r)
		}
	}
}

func TestApproveRefusesMissingSafetyFields(t *testing.T) {
	for _, pr := range []string{
		`{"state":"open","user":{"login":"them"},"head":{"sha":"` + shaA + `"}}`,
		`{"state":"open","draft":false,"head":{"sha":"` + shaA + `"}}`,
	} {
		f := &fakeApprovalGH{user: `{"login":"me"}`, pr: pr}
		if _, err := (&Approver{Run: f.run}).Approve(context.Background(), req()); err == nil || f.posted() {
			t.Fatal("missing author or draft status must not produce an approval")
		}
	}
}

func TestApproveSubmitErrorAndWrongPin(t *testing.T) {
	f := &fakeApprovalGH{user: `{"login":"me"}`, pr: prJSON("open", false, "them", shaA), reviewErr: errors.New("HTTP 422")}
	if _, err := (&Approver{Run: f.run}).Approve(context.Background(), req()); err == nil || !strings.Contains(err.Error(), "HTTP 422") {
		t.Fatalf("got %v", err)
	}
	f = &fakeApprovalGH{user: `{"login":"me"}`, pr: prJSON("open", false, "them", shaA),
		review: `{"id":1,"state":"APPROVED","commit_id":"` + shaB + `"}`}
	if _, err := (&Approver{Run: f.run}).Approve(context.Background(), req()); err == nil {
		t.Fatal("expected pin mismatch error")
	}
}
