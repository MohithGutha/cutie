package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/github"
)

func TestReviewProgressCountsRequestsWithoutDoubleCounting(t *testing.T) {
	r := github.Readiness{
		Reviews:  []github.ReviewerState{{Login: "alice", State: "APPROVED"}, {Login: "bob", State: "COMMENTED"}},
		Requests: []github.ReviewRequest{{Kind: "user", Login: "alice", Name: "alice"}, {Kind: "team", Name: "acme/security"}},
	}
	done, total := reviewProgress(r)
	if done != 1 || total != 3 {
		t.Fatalf("got %d/%d, want 1/3: re-requested Alice is pending and the team is separate", done, total)
	}
}

func TestPRRowShowsOnlyCompleteReviewerProgress(t *testing.T) {
	m := taskModel(t, config.Config{}, tabMine)
	p := github.PR{Repo: "acme/api", RepoName: "api", Number: 42, Title: "change", ReviewersComplete: true,
		Reviewers: []github.Reviewer{{Login: "maya", State: "APPROVED"}, {Login: "maya", State: "REQUESTED"}, {Login: "leo", State: "APPROVED"}}}
	line := ansi.Strip(m.renderPR(p, "", 0, 120))
	if !strings.Contains(line, "resp") || !strings.Contains(line, "1/2") {
		t.Fatalf("missing accurate row progress: %s", line)
	}
	p.ReviewersComplete = false
	line = ansi.Strip(m.renderPR(p, "", 0, 120))
	if strings.Contains(line, "resp") {
		t.Fatalf("incomplete data produced a progress bar: %s", line)
	}
}

func TestReadinessShowsReviewersChecksAndAllThreadComments(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	p := *m.selectedPR()
	ok := github.Availability{Loaded: true, Complete: true}
	m.readiness = &github.Readiness{Repo: p.Repo, Number: p.Number, HeadOID: p.HeadOID, State: "OPEN", Meta: ok, ReviewersAvail: ok, ThreadsAvail: ok, ChecksAvail: ok,
		Requests: []github.ReviewRequest{{Kind: "user", Name: "maya", Login: "maya"}},
		Reviews:  []github.ReviewerState{{Login: "leo", State: "APPROVED"}},
		Checks:   []github.CheckContext{{Name: "unit tests", State: github.CheckPass}, {Name: "security scan", State: github.CheckFail}},
		Threads:  []github.ReviewThread{{Path: "server.go", Line: 10, CommentsComplete: true, Comments: []github.ReviewComment{{Author: "maya", Body: "First comment"}, {Author: "leo", Body: "Second reply"}}}, {Path: "client.go", Line: 20, Resolved: true, CommentsComplete: true, Comments: []github.ReviewComment{{Author: "pat", Body: "Resolved discussion"}}}},
	}
	_, lines := m.readinessDetail(p, 80)
	text := ansi.Strip(strings.Join(lines, "\n"))
	for _, want := range []string{"maya", "leo", "1/2 responded", "unit tests", "security scan", "server.go:10", "First comment", "Second reply", "client.go:20", "resolved", "Resolved discussion"} {
		if !strings.Contains(text, want) {
			t.Errorf("review detail omitted %q", want)
		}
	}
}

func TestDemoApprovalRequiresConfirmationAndUpdatesQueue(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	m.width, m.height = 140, 32
	p := *m.selectedPR()
	m.queue = []string{p.Key()}
	m.syncReadiness()
	m, cmd := press(t, m, "V")
	if m.approvePrompt == nil || m.approvalPending[p.Key()] || cmd != nil {
		t.Fatal("first V must only show confirmation")
	}
	m, cmd = press(t, m, "esc")
	if m.approvePrompt != nil || m.approvalPending[p.Key()] || cmd != nil {
		t.Fatal("cancelling approval should not submit")
	}
	m, _ = press(t, m, "V")
	m, cmd = press(t, m, "V")
	if cmd == nil || !m.approvalPending[p.Key()] {
		t.Fatal("confirmed approval was not submitted")
	}
	msg, ok := cmd().(approvalMsg)
	if !ok || msg.err != nil {
		t.Fatalf("demo approval returned %T: %+v", msg, msg)
	}
	next, _ := m.Update(msg)
	m = next.(model)
	var approved bool
	for _, got := range m.review {
		if got.Key() == p.Key() && got.Status == github.StatusReviewed {
			approved = true
		}
	}
	if !approved || len(m.queue) != 0 {
		t.Fatal("successful approval did not update the PR and remove it from the queue")
	}
}

func TestApprovalRejectsChangedCommit(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	m.syncReadiness()
	m, _ = press(t, m, "V")
	if m.approvePrompt == nil {
		t.Fatal("confirmation did not open")
	}
	for i := range m.review {
		if m.review[i].Key() == m.approvePrompt.key {
			m.review[i].HeadOID = "changed"
		}
	}
	m, cmd := press(t, m, "V")
	if m.approvePrompt != nil || len(m.approvalPending) > 0 || cmd != nil {
		t.Fatal("approval must not be sent for a changed commit")
	}
}

func TestClickApprovalOpensConfirmation(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	m.width, m.height = 140, 32
	m.syncReadiness()
	p := *m.selectedPR()
	detail := m.panels().detail
	_, lines := m.readinessDetail(p, detail.w-2)
	row := -1
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(ansi.Strip(line)), "V ") {
			row = i
			break
		}
	}
	if row < 0 {
		t.Fatal("approval action is missing")
	}
	next, _ := m.Update(tea.MouseMsg{X: detail.x + 2, Y: detail.y + 1 + row, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if next.(model).approvePrompt == nil {
		t.Fatal("clicking approval did not open confirmation")
	}
}

func TestIncompleteMetadataCannotBeApproved(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	m.syncReadiness()
	m.readiness.Meta.Complete = false
	m, cmd := press(t, m, "V")
	if m.approvePrompt != nil || len(m.approvalPending) != 0 || cmd != nil {
		t.Fatal("incomplete PR identity must not open or submit an approval")
	}
}

func TestLateReadinessResultDoesNotReplaceCurrentPR(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	m.syncReadiness()
	key := m.readinessToken
	m, _ = press(t, m, "down")
	selected := m.selectedPR().Key()
	if m.readinessToken == key {
		t.Fatal("selection did not change the focused PR")
	}
	next, _ := m.Update(readinessMsg{token: key, data: github.Readiness{Repo: "wrong", Number: 123}})
	got := next.(model)
	if got.readiness == nil || got.readiness.Repo != got.selectedPR().Repo || got.selectedPR().Key() != selected {
		t.Fatal("a late response replaced the newly selected PR's details")
	}
}

// A GitHub poll lands about once a minute, often while the details are being read.
func TestPollKeepsDetailsScrollAndApproval(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := taskModel(t, config.Config{}, tabReview)
	m.width, m.height = 140, 24
	m.syncReadiness()
	m.cfg.Demo = false // from here on the commands would call GitHub, so none is run
	shown := m.readiness
	m.detailOffset = 3
	poll := func(m model) model {
		t.Helper()
		before := m.readinessToken
		next, _ := m.Update(prsMsg{snap: github.Snapshot{Login: "you", Mine: m.mine, Review: m.review}})
		got := next.(model)
		if got.readinessToken == before {
			t.Fatal("the poll did not fetch the details again")
		}
		return got
	}
	m = poll(m)
	if m.readiness != shown || m.readinessLoading || m.detailOffset != 3 {
		t.Fatalf("poll cleared the panel: loading %v, offset %d", m.readinessLoading, m.detailOffset)
	}

	m, _ = press(t, m, "V")
	m = poll(m)
	if m.approvePrompt == nil {
		t.Fatal("poll closed the approval confirmation though the commit did not change")
	}
	key := m.approvePrompt.key
	m, _ = press(t, m, "V")
	if !m.approvalPending[key] {
		t.Fatal("approval was dropped after a poll")
	}

	next, _ := m.Update(readinessMsg{token: m.readinessToken, err: errors.New("offline")})
	m = next.(model)
	_, lines := m.readinessDetail(*m.selectedPR(), 100)
	if text := ansi.Strip(strings.Join(lines, "\n")); !strings.Contains(text, "refresh failed: offline") || !strings.Contains(text, "Review threads") {
		t.Fatal("a failed refresh must keep the details and say they are old")
	}
}

func TestNewCommitDropsOldDetails(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	m.syncReadiness()
	m.cfg.Demo = false
	key := m.selectedPR().Key()
	for i := range m.review {
		if m.review[i].Key() == key {
			m.review[i].HeadOID = "newcommit"
		}
	}
	if cmd := m.syncReadiness(); cmd == nil || m.readiness != nil || !m.readinessLoading {
		t.Fatal("details of the old commit are still shown for the new one")
	}
}

func TestIncompleteReviewDataIsVisible(t *testing.T) {
	m := taskModel(t, config.Config{}, tabReview)
	m.syncReadiness()
	m.readiness.ChecksAvail = github.Availability{Err: "GitHub unavailable"}
	_, lines := m.readinessDetail(*m.selectedPR(), 100)
	text := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(text, "checks") || !strings.Contains(text, "Incomplete: GitHub unavailable") {
		t.Fatal("partial checks must not look complete")
	}
}
