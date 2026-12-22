package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/utils"
)

// requestApproval opens a confirmation bound to the exact PR and head the user saw.
func (m model) requestApproval() (model, tea.Cmd) {
	p := m.selectedPR()
	if p == nil {
		m.setStatus("Select a pull request to approve", true)
		return m, nil
	}
	if p.Mine || (m.login != "" && strings.EqualFold(p.Author, m.login)) {
		m.setStatus("You cannot approve your own pull request", true)
		return m, nil
	}
	if p.IsDraft {
		m.setStatus("Draft pull requests cannot be approved here", true)
		return m, nil
	}
	if m.approvalPending[p.Key()] {
		m.setStatus("Approval is already being submitted", true)
		return m, nil
	}
	if m.inflight[p.Key()] {
		m.setStatus("Wait for the current agent operation before approving", true)
		return m, nil
	}
	if m.readinessLoading || m.readiness == nil || m.readinessError != "" {
		m.setStatus("Wait for review details before approving", true)
		return m, nil
	}
	if age := time.Since(m.readiness.FetchedAt); age > max(2*time.Minute, 2*m.cfg.Interval) {
		m.setStatus("These details are from "+utils.Ago(m.readiness.FetchedAt)+" ago: wait for the refresh before approving", true)
		return m, nil
	}
	r := m.readiness
	if !r.Meta.Loaded || !r.Meta.Complete || r.HeadOID == "" || r.HeadOID != p.HeadOID {
		m.setStatus("PR commit or details changed; refresh before approving", true)
		return m, nil
	}
	if r.State != "OPEN" || r.Draft {
		m.setStatus("Only open, non-draft pull requests can be approved", true)
		return m, nil
	}
	owner, repo, ok := strings.Cut(p.Repo, "/")
	if !ok || owner == "" || repo == "" || strings.Contains(repo, "/") {
		m.setStatus("Invalid GitHub repository", true)
		return m, nil
	}
	checks := "unknown or incomplete"
	if r.ChecksAvail.Complete {
		if len(r.Checks) == 0 {
			checks = "none reported"
		} else {
			var pass, fail, pending, skipped int
			for _, c := range r.Checks {
				switch c.State {
				case github.CheckPass:
					pass++
				case github.CheckFail:
					fail++
				case github.CheckPending:
					pending++
				case github.CheckSkip:
					skipped++
				}
			}
			checks = fmt.Sprintf("%d passed, %d failed, %d pending, %d skipped", pass, fail, pending, skipped)
		}
	}
	threads := "unknown or incomplete"
	if r.ThreadsAvail.Complete {
		n := 0
		for _, t := range r.Threads {
			if !t.Resolved {
				n++
			}
			if !t.CommentsComplete {
				threads = "comments incomplete"
			}
		}
		if threads != "comments incomplete" {
			threads = fmt.Sprint(n)
		}
	}
	a, live := m.byName[prWork(*p).agent]
	activeAgent := live && (a.Status == "working" || a.Status == "blocked")
	m.approvePrompt = &approvalPrompt{request: github.ApprovalRequest{Owner: owner, Repo: repo, Number: p.Number, ExpectedSHA: r.HeadOID}, key: p.Key(), title: p.Title, checks: checks, threads: threads, incomplete: r.Incomplete(), activeAgent: activeAgent}
	m.actions, m.history, m.usageView, m.help, m.linkMode, m.detailOffset = false, false, false, false, false, 0
	m.setStatus("Confirm approval of "+p.Key()+" at "+r.HeadOID+" with V; Esc cancels", false)
	return m, nil
}

func (m model) confirmApproval() (model, tea.Cmd) {
	prompt := m.approvePrompt
	if prompt == nil {
		return m, nil
	}
	p := m.selectedPR()
	if p == nil || p.Key() != prompt.key || p.HeadOID != prompt.request.ExpectedSHA || m.readiness == nil || m.readiness.HeadOID != prompt.request.ExpectedSHA || !m.readiness.Meta.Complete {
		m.approvePrompt = nil
		m.setStatus("Approval cancelled: PR or commit changed; refresh", true)
		return m, nil
	}
	if m.approvalPending == nil {
		m.approvalPending = map[string]bool{}
	}
	m.approvalPending[prompt.key] = true
	m.approvePrompt = nil
	m.setStatus("Submitting approval for "+prompt.key+"…", false)
	demo := m.cfg.Demo
	return m, func() tea.Msg {
		if demo {
			return approvalMsg{key: prompt.key, sha: prompt.request.ExpectedSHA, result: github.ApprovalResult{State: "APPROVED", CommitID: prompt.request.ExpectedSHA}}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		r, err := github.NewApprover().Approve(ctx, prompt.request)
		return approvalMsg{key: prompt.key, sha: prompt.request.ExpectedSHA, result: r, err: err}
	}
}

func (m *model) applyDemoApprovals(s *github.Snapshot) {
	for i := range s.Review {
		p := &s.Review[i]
		if sha, ok := m.demoApprovals[p.Key()]; ok && sha == p.HeadOID {
			m.applyDemoApproval(p)
		}
	}
}

func (m model) applyDemoApproval(p *github.PR) {
	p.Status = github.StatusReviewed
	login := m.login
	if login == "" {
		login = "you"
	}
	for i := range p.Reviewers {
		if strings.EqualFold(p.Reviewers[i].Login, login) {
			p.Reviewers[i].State = "APPROVED"
			return
		}
	}
	p.Reviewers = append(p.Reviewers, github.Reviewer{Login: login, State: "APPROVED"})
}

// approvalAt detects only the explicit approval row in the focused PR detail.
func (m model) approvalAt(x, y int) bool {
	if m.approvePrompt != nil || m.actions || m.history || m.help || m.linkMode || m.usageView || !m.detailContains(x, y) {
		return false
	}
	p := m.selectedPR()
	if p == nil || p.Mine || p.IsDraft {
		return false
	}
	_, lines := m.readinessDetail(*p, m.panels().detail.w-2)
	i := m.detailLine(y)
	if i < 0 || i >= len(lines) {
		return false
	}
	fields := strings.Fields(ansi.Strip(lines[i]))
	return len(fields) > 0 && fields[0] == "V"
}

func (m model) approvalModalAt(x, y int) (string, bool) {
	if m.approvePrompt == nil || !m.detailContains(x, y) {
		return "", false
	}
	_, lines := m.approvalDetail(m.panels().detail.w - 2)
	i := m.detailLine(y)
	if i < 0 || i >= len(lines) {
		return "", false
	}
	fields := strings.Fields(ansi.Strip(lines[i]))
	if len(fields) > 0 && (fields[0] == "V" || fields[0] == "esc") {
		return fields[0], true
	}
	return "", false
}
