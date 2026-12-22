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

type approvalPrompt struct {
	request                 github.ApprovalRequest
	key, title              string
	checks, threads         string
	incomplete, activeAgent bool
}

// readinessDelay is how long a PR stays focused before its details are fetched, so moving
// through the list does not start a fetch for every row passed.
const readinessDelay = 250 * time.Millisecond

// syncReadiness fetches the focused PR's details and cancels obsolete requests. Each
// GitHub poll fetches them again, since checks change without updatedAt; until the new
// answer arrives the panel keeps the last one, as long as the PR and its commit are the same.
func (m *model) syncReadiness() tea.Cmd {
	p := m.selectedPR()
	if m.approvePrompt != nil && (p == nil || p.Key() != m.approvePrompt.key || p.HeadOID != m.approvePrompt.request.ExpectedSHA) {
		m.approvePrompt = nil
		m.setStatus("Approval cancelled: the selected PR or its commit changed", true)
	}
	if p == nil {
		if m.readinessCancel != nil {
			m.readinessCancel()
			m.readinessCancel = nil
		}
		m.readinessFocus, m.readinessToken, m.readinessError, m.readiness, m.readinessLoading = "", "", "", nil, false
		return nil
	}
	focus := detailKey(*p)
	token := fmt.Sprintf("%s:%d", focus, m.refreshed.UnixNano())
	if token == m.readinessToken {
		return nil
	}
	if m.readinessCancel != nil {
		m.readinessCancel()
	}
	if focus != m.readinessFocus {
		m.readiness, m.readinessError = m.details[focus], "" // seen before: shown until the new answer
	}
	m.readinessFocus, m.readinessToken, m.readinessLoading = focus, token, m.readiness == nil
	if m.cfg.Demo {
		r := demoReadiness(*p)
		m.readiness, m.readinessLoading, m.readinessCancel = &r, false, nil
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	m.readinessCancel = cancel
	repo, number, be := p.Repo, p.Number, m.be
	return func() tea.Msg {
		defer cancel()
		select {
		case <-ctx.Done():
			return readinessMsg{token: token, err: ctx.Err()}
		case <-time.After(readinessDelay):
		}
		r, err := be.Readiness(ctx, repo, number)
		return readinessMsg{token: token, data: r, err: err}
	}
}

func demoReadiness(p github.PR) github.Readiness {
	r := listReadiness(p)
	r.FetchedAt = time.Now()
	if p.Repo == "acme/api" && p.Number == 409 {
		r.Threads = append(r.Threads, github.ReviewThread{
			Path: "search/index_test.go", Line: 25, Resolved: true, ResolvedBy: "maya", CommentsComplete: true, TotalComments: 2,
			Comments: []github.ReviewComment{{Author: "maya", Body: "Please cover the empty batch case."}, {Author: "leo", Body: "Added the regression test."}},
		})
	}
	return r
}

// listReadiness is what the PR list already knows, shown while the full details load:
// open threads by their first comment only.
func listReadiness(p github.PR) github.Readiness {
	ok := github.Availability{Loaded: true, Complete: true}
	r := github.Readiness{Repo: p.Repo, Number: p.Number, Title: p.Title, URL: p.URL, State: "OPEN", Draft: p.IsDraft, BaseRef: p.Base, HeadRef: p.Branch, HeadOID: p.HeadOID, ChecksHeadOID: p.HeadOID, ReviewDecision: p.Decision, CheckRollup: p.CI, Conflict: github.ConflictUnknown, Meta: ok, ReviewersAvail: ok, ThreadsAvail: ok, ChecksAvail: ok}
	for _, v := range p.Reviewers {
		if v.State == "REQUESTED" {
			r.Requests = append(r.Requests, github.ReviewRequest{Kind: "user", Name: v.Login, Login: v.Login})
		} else {
			r.Reviews = append(r.Reviews, github.ReviewerState{Login: v.Login, State: v.State})
		}
	}
	for _, c := range p.Checks {
		r.Checks = append(r.Checks, github.CheckContext{Name: c.Name, State: c.State})
	}
	for _, t := range p.Threads {
		r.Threads = append(r.Threads, github.ReviewThread{Path: t.Path, Line: t.Line, CommentsComplete: true, TotalComments: 1, Comments: []github.ReviewComment{{Author: t.Author, Body: t.Body}}})
	}
	return r
}

// reviewProgress counts reviewers who responded, not approvals or review completion.
// Outstanding requests override an earlier response; team requests are separate entries.
func reviewProgress(r github.Readiness) (responded, total int) {
	states := map[string]bool{}
	for i, v := range r.Reviews {
		id := strings.ToLower(v.Login)
		if id == "" || id == "ghost" {
			id = fmt.Sprintf("review:%d", i)
		}
		states[id] = v.State == "APPROVED" || v.State == "CHANGES_REQUESTED" || v.State == "COMMENTED"
	}
	for i, q := range r.Requests {
		id := strings.ToLower(q.Login)
		if id == "" {
			id = fmt.Sprintf("%s:%s", q.Kind, strings.ToLower(q.Name))
		}
		if q.Name == "" {
			id = fmt.Sprintf("request:%d", i)
		}
		states[id] = false
	}
	for _, done := range states {
		if done {
			responded++
		}
	}
	return responded, len(states)
}

func listReviewProgress(p github.PR) (responded, total int) {
	states := map[string]bool{}
	for _, r := range p.Reviewers {
		id := strings.ToLower(r.Login)
		if r.Kind == "team" {
			id = "team:" + id
		}
		if r.State != "REQUESTED" {
			states[id] = r.State == "APPROVED" || r.State == "CHANGES_REQUESTED" || r.State == "COMMENTED"
		}
	}
	for _, r := range p.Reviewers {
		if r.State == "REQUESTED" {
			id := strings.ToLower(r.Login)
			if r.Kind == "team" {
				id = "team:" + id
			}
			states[id] = false
		}
	}
	for _, done := range states {
		if done {
			responded++
		}
	}
	return responded, len(states)
}

// countBar is neutral: a finished check may have failed, so completion is not success.
func countBar(done, total, width int) string {
	if total <= 0 {
		return faint.Render(strings.Repeat("━", width))
	}
	n := min(max((done*width+total/2)/total, 0), width)
	return accent.Render(strings.Repeat("━", n)) + faint.Render(strings.Repeat("━", width-n))
}

func sectionStatus(a github.Availability) string {
	if a.Complete {
		return ""
	}
	if a.Err != "" {
		return "Incomplete: " + a.Err
	}
	return "Incomplete or unavailable"
}

func cleanReviewText(s string) string {
	return ansi.Strip(strings.ReplaceAll(s, "\r", ""))
}

// readinessDetail presents every fetched reviewer, check, thread and comment. Content
// stays scrollable rather than truncating individual comments to a single line.
func (m model) readinessDetail(p github.PR, w int) (string, []string) {
	var lines []string
	add := func(s ...string) { lines = append(lines, s...) }
	add(prettyTitle(p.Title, bold))
	if reason := m.attentionReason(p); reason != "" {
		add(bad.Bold(true).Render(reason))
	}
	star := ""
	if m.isPriority(p) {
		star = "★ "
	}
	add(dim.Render(fmt.Sprintf("%s → %s · %s@%s", p.Branch, p.Base, star, p.Author)))
	if a, ok := m.byName[prWork(p).agent]; ok {
		if !p.Mine && a.Status == "working" {
			add(accent.Render(m.reviewActivity()))
		} else {
			state := agentState(a.Status)
			if c := agentUsage(a); c != "" {
				state += dim.Render(" · ") + c
			}
			add(kv("agent", state))
		}
	}
	if !p.Mine && !p.IsDraft {
		add(key("V", "approve this PR on GitHub"))
	}
	add(rule(w))
	var r github.Readiness
	if m.readiness != nil {
		r = *m.readiness
		age := utils.Ago(r.FetchedAt)
		switch {
		case m.readinessError != "":
			add(bad.Render("Details from " + age + " ago; refresh failed: " + m.readinessError))
		case time.Since(r.FetchedAt) > max(2*time.Minute, 2*m.cfg.Interval):
			add(warn.Render("Details from " + age + " ago; refreshing…"))
		}
	} else {
		r = listReadiness(p)
		if m.readinessError != "" {
			add(bad.Render("Only the summary; full details unavailable: "+m.readinessError), dim.Render("Press r to retry"))
		} else {
			add(dim.Render("Summary; loading every thread and check…"))
		}
	}
	if r.HeadOID != "" && r.HeadOID != p.HeadOID {
		add(bad.Render("PR commit changed. Press r to refresh before approving."))
	}
	if s := sectionStatus(r.Meta); s != "" {
		add(bad.Render(s))
	}
	status := strings.ToLower(r.State)
	if status == "" {
		status = "unknown"
	}
	if r.ReviewDecision != "" {
		status += " · " + strings.ToLower(strings.ReplaceAll(r.ReviewDecision, "_", " "))
	}
	add(kv("status", status))
	switch r.Conflict {
	case github.ConflictNone:
		add(kv("conflicts", "none reported"))
	case github.ConflictPresent:
		add(kv("conflicts", bad.Render("conflicts detected")))
	default:
		add(kv("conflicts", "unknown"))
	}
	if r.MergeState != "" {
		add(kv("merge", strings.ToLower(r.MergeState)))
	}
	responded, total := reviewProgress(r)
	if !r.ReviewersAvail.Complete {
		add(kv("reviewers", "incomplete"))
	} else if total == 0 {
		add(kv("reviewers", "none reported"))
	} else {
		add(kv("responses", fmt.Sprintf("%s %d/%d responded", countBar(responded, total, 8), responded, total)))
	}
	if !r.ChecksAvail.Complete {
		add(kv("checks", "incomplete"))
	} else if len(r.Checks) == 0 {
		add(kv("checks", "none reported"))
	} else {
		var passed, failed, pending, skipped int
		for _, c := range r.Checks {
			switch c.State {
			case github.CheckPass:
				passed++
			case github.CheckFail:
				failed++
			case github.CheckPending:
				pending++
			case github.CheckSkip:
				skipped++
			}
		}
		add(kv("checks", fmt.Sprintf("%d passed · %d failed · %d pending · %d skipped", passed, failed, pending, skipped)))
	}
	if !r.ThreadsAvail.Complete {
		add(kv("threads", "incomplete"))
	} else {
		open := 0
		commentsIncomplete := false
		for _, t := range r.Threads {
			if !t.Resolved {
				open++
			}
			if !t.CommentsComplete {
				commentsIncomplete = true
			}
		}
		summary := fmt.Sprintf("%d open / %d total", open, len(r.Threads))
		if commentsIncomplete {
			summary += " · comments incomplete"
		}
		add(kv("threads", summary))
	}
	if r.HeadOID != "" {
		add(kv("commit", r.HeadOID))
	}
	add("", bold.Render("Reviewer responses"))
	if s := sectionStatus(r.ReviewersAvail); s != "" {
		add(bad.Render(s))
	}
	if total > 0 && r.ReviewersAvail.Complete {
		add(dim.Render("Responses are not approval requirements; team requests count separately."))
	}
	if len(r.Requests)+len(r.Reviews) == 0 && r.ReviewersAvail.Complete {
		add(dim.Render("No reviewers or review requests"))
	}
	for _, q := range r.Requests {
		add("  " + cleanReviewText(q.Name) + " · requested (" + q.Kind + ")")
	}
	for _, v := range r.Reviews {
		state := strings.ToLower(strings.ReplaceAll(v.State, "_", " "))
		if v.Stale {
			state += " · earlier commit"
		}
		add("  " + cleanReviewText(v.Login) + " · " + state)
	}
	add("", bold.Render("Checks"))
	if s := sectionStatus(r.ChecksAvail); s != "" {
		add(bad.Render(s))
	}
	if r.CheckRollup != "" {
		add("  Overall: " + strings.ToLower(r.CheckRollup))
	}
	if len(r.Checks) == 0 && r.ChecksAvail.Complete {
		add(dim.Render("  No checks reported"))
	}
	if len(r.Checks) > 0 && r.ChecksAvail.Complete {
		done := 0
		for _, c := range r.Checks {
			if c.State != github.CheckPending {
				done++
			}
		}
		add(fmt.Sprintf("%s  %d/%d finished", countBar(done, len(r.Checks), 10), done, len(r.Checks)))
	}
	for _, c := range r.Checks {
		state := map[github.CheckState]string{github.CheckPass: "passed", github.CheckFail: "failed", github.CheckPending: "pending", github.CheckSkip: "skipped"}[c.State]
		if c.Conclusion != "" {
			state += " (" + strings.ToLower(c.Conclusion) + ")"
		}
		if c.Required {
			state += " · required"
		}
		add("  " + cleanReviewText(c.Name) + " · " + state)
	}
	add("", bold.Render(fmt.Sprintf("Review threads (%d)", len(r.Threads))))
	if s := sectionStatus(r.ThreadsAvail); s != "" {
		add(bad.Render(s))
	}
	if len(r.Threads) == 0 && r.ThreadsAvail.Complete {
		add(dim.Render("  No review threads"))
	}
	for _, t := range r.Threads {
		state := "open"
		if t.Resolved {
			state = "resolved"
		}
		if t.Outdated {
			state += " · outdated"
		}
		loc := cleanReviewText(t.Path)
		line := t.Line
		if line == 0 {
			line = t.OriginalLine
		}
		if line > 0 {
			loc += fmt.Sprintf(":%d", line)
		}
		add("", bold.Render("  "+loc+" · "+state))
		if t.ResolvedBy != "" {
			add(dim.Render("  Resolved by @" + cleanReviewText(t.ResolvedBy)))
		}
		for _, c := range t.Comments {
			name := cleanReviewText(c.Author)
			if name == "" {
				name = "unknown"
			}
			add("  @" + name)
			body := cleanReviewText(c.Body)
			if body == "" {
				body = "(empty comment)"
			}
			for _, row := range strings.Split(ansi.Wrap(body, max(w-4, 1), ""), "\n") {
				add("    " + row)
			}
		}
		if !t.CommentsComplete {
			add(bad.Render("  Comments incomplete: " + t.CommentsErr))
		}
	}
	return fmt.Sprintf("%s #%d · review readiness", p.Repo, p.Number), lines
}

func (m model) attentionReason(p github.PR) string {
	if a, ok := m.byName[prWork(p).agent]; ok && a.Status == "blocked" {
		return "Agent waiting for you"
	}
	if p.Mine && p.Open() > 0 {
		return fmt.Sprintf("%d review thread(s) need your reply", p.Open())
	}
	if p.Status.Actionable() {
		return p.Status.Label()
	}
	if p.Mine && (p.CI == "FAILURE" || p.CI == "ERROR") {
		return "A check failed"
	}
	return ""
}

func (m model) reviewActivity() string {
	frames := [...]string{"▰▱▱▱", "▱▰▱▱", "▱▱▰▱", "▱▱▱▰"}
	if m.cfg.NoAnimation {
		return "Reviewing"
	}
	return "Reviewing [" + frames[m.logoFrame%len(frames)] + "]"
}

func (m model) approvalDetail(w int) (string, []string) {
	p := m.approvePrompt
	lines := []string{bad.Bold(true).Render("This posts an approval to GitHub."), p.key, cleanReviewText(p.title)}
	sha := p.request.ExpectedSHA
	chunk := max(w-8, 1)
	for first := true; len(sha) > 0; first = false {
		n := min(len(sha), chunk)
		prefix := "        "
		if first {
			prefix = "Commit: "
		}
		lines = append(lines, prefix+sha[:n])
		sha = sha[n:]
	}
	if p.incomplete {
		lines = append(lines, bad.Render("Warning: review data is incomplete."))
	}
	if p.activeAgent {
		lines = append(lines, bad.Render("Warning: review agent may still post."))
	}
	lines = append(lines, "Checks: "+p.checks, "Unresolved threads: "+p.threads, "", key("V", "confirm approval"), key("esc", "cancel"))
	if m.cfg.Demo {
		lines[0] = warn.Render("Demo only: no approval will be posted.")
	}
	return "Confirm PR approval", lines
}
