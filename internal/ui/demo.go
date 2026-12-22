package ui

import (
	"strconv"
	"strings"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/github"
	"github.com/rohansharmasitoula/cutie/internal/herdr"
	"github.com/rohansharmasitoula/cutie/internal/omp"
	"github.com/rohansharmasitoula/cutie/internal/system"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
	"github.com/rohansharmasitoula/cutie/internal/usage"
)

// Demo mode (CUTIE_DEMO=1) shows made-up PRs, agents and usage, and calls neither
// GitHub, herdr nor omp. It exists for screenshots and for trying cutie out.

func demoPRs() (mine, review []github.PR) {
	now := time.Now()
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	pr := func(repo string, n int, title, author, branch, base string, st github.Status, mineSide bool) github.PR {
		return github.PR{
			Repo: "acme/" + repo, RepoName: repo, Number: n, Title: title, Author: author,
			URL: "https://github.com/acme/" + repo + "/pull/" + strconv.Itoa(n), Branch: branch, Base: base,
			HeadOID: "4f2c9a1e", Status: st, Mine: mineSide, CI: "SUCCESS", ReviewersComplete: true,
			UpdatedAt: ago(time.Duration(n%9+1) * time.Hour), LastCommit: ago(time.Duration(n%5+1) * 7 * time.Hour),
		}
	}
	checks := []github.Check{{Name: "lint", State: github.CheckPass}, {Name: "unit", State: github.CheckPass}, {Name: "e2e", State: github.CheckFail}}

	auth := pr("api", 412, "Feat | Auth | rotate refresh tokens on every use", "you", "you/412-rotate-tokens", "main", github.StatusNeedsWork, true)
	auth.CI, auth.Checks = "FAILURE", checks
	auth.Decision = "CHANGES_REQUESTED"
	auth.Reviewers = []github.Reviewer{{Login: "maya", State: "CHANGES_REQUESTED"}, {Login: "leo", State: "REQUESTED"}}
	auth.Threads = []github.Thread{
		{Author: "maya", Path: "auth/refresh.go", Line: 88, Body: "concern: the old token stays valid until expiry, so a stolen one keeps working after rotation."},
		{Author: "maya", Path: "auth/refresh_test.go", Line: 12, Body: "suggestion: add a test that replays a rotated token and expects 401."},
		{Author: "leo", Path: "docs/auth.md", Line: 40, Body: "question: should the docs mention the new grace window?", OnReviewer: true},
	}
	stack1 := pr("api", 418, "Feat | Billing | usage meter read model", "you", "you/418-usage-meter", "main", github.StatusInReview, true)
	stack2 := pr("api", 421, "Feat | Billing | invoices read from the usage meter", "you", "you/421-invoices", "you/418-usage-meter", github.StatusInReview, true)
	stack2.CI = "PENDING"
	web := pr("web", 233, "Fix | Dashboard | empty state flickers on slow networks", "you", "you/233-empty-state", "main", github.StatusApproved, true)
	draft := pr("infra", 97, "Chore | CI | cache Go modules between jobs", "you", "you/97-go-cache", "main", github.StatusDraft, true)
	mine = []github.PR{auth, stack1, stack2, web, draft}

	r1 := pr("web", 240, "Feat | Settings | team roles page", "maya", "maya/240-roles", "main", github.StatusToReview, false)
	r2 := pr("api", 409, "Perf | Search | batch index writes", "leo", "leo/409-batch-index", "main", github.StatusReRequested, false)
	r2.Reviewers = []github.Reviewer{{Login: "maya", State: "APPROVED"}, {Login: "you", State: "REQUESTED"}}
	r2.CI = "PENDING"
	r2.Checks = []github.Check{{Name: "lint", State: github.CheckPass}, {Name: "unit", State: github.CheckPass}, {Name: "integration", State: github.CheckPending}}
	r2.Threads = []github.Thread{{Author: "you", Path: "search/index.go", Line: 51, Body: "the batch size should come from config"}}
	r3 := pr("infra", 102, "Feat | Terraform | staging Redis cluster", "sam", "sam/102-redis", "main", github.StatusReviewed, false)
	review = []github.PR{r1, r2, r3}
	return mine, review
}

func demoAgents(mine, review []github.PR, issues []github.Issue) []herdr.Agent {
	agent := func(name, status string, cost float64) herdr.Agent {
		return herdr.Agent{Name: name, Kind: "omp", Status: status, PaneID: "w2:" + name, Cost: cost}
	}
	return []herdr.Agent{
		agent(agents.Name(mine[0]), "working", 3.12),
		agent(agents.Name(review[1]), "blocked", 1.48),
		agent(agents.Name(review[0]), "working", 0.29),
		agent(agents.Name(mine[1]), "done", 6.35),
		agent(agents.IssueName(issues[0]), "working", 0.87),
		{Kind: "omp", Status: "idle", PaneID: "w1:p1", Title: "π main: planning the Q3 migration", Cost: 0.92},
	}
}

func demoIssues() []github.Issue {
	now := time.Now()
	issue := func(repo string, n int, title, author string, labels []string, comments int, age time.Duration, body string) github.Issue {
		return github.Issue{
			Repo: "acme/" + repo, RepoName: repo, Number: n, Title: title, Author: author, Labels: labels,
			URL: "https://github.com/acme/" + repo + "/issues/" + strconv.Itoa(n), Comments: comments, Body: body,
			CreatedAt: now.Add(-4 * age), UpdatedAt: now.Add(-age),
		}
	}
	search := issue("api", 430, "Rate-limit the public search endpoint", "maya", []string{"backend", "security"}, 4, 3*time.Hour,
		"Search has no limit per API key, so one client can starve the others.\n\nAcceptance:\n- 60 requests a minute per key, configurable\n- 429 with a Retry-After header\n- a metric for rejected requests")
	search.Linked = []github.LinkedPR{{Repo: "acme/api", Number: 431, URL: "https://github.com/acme/api/pull/431", State: "OPEN", IsDraft: true}}
	return []github.Issue{
		search,
		issue("web", 251, "Dark mode for the settings pages", "leo", []string{"frontend"}, 1, 26*time.Hour,
			"The settings pages ignore the theme toggle and stay light."),
		issue("infra", 110, "Alert when the job queue backs up", "sam", []string{"ops"}, 0, 72*time.Hour,
			"Page on-call when the queue is over 1,000 jobs for 10 minutes."),
	}
}

// demoTasks are made-up ClickUp and Linear tasks. The Linear teams match the demo's
// CUTIE_REPO_MAP (api, web), so their agents start at once; the ClickUp lists do not,
// so enter opens the repo picker.
func demoTasks(src tracker.Source) []tracker.Task {
	now := time.Now()
	day := func(n int) time.Time { y, m, d := now.Date(); return time.Date(y, m, d+n, 0, 0, 0, 0, time.Local) }
	if src == tracker.ClickUp {
		task := func(id, title, status string, started bool, prio int, list string, age time.Duration, desc string) tracker.Task {
			return tracker.Task{
				Source: tracker.ClickUp, ID: id, Ref: "CU-" + id, Title: title, URL: "https://app.clickup.com/t/" + id,
				Status: status, Started: started, Priority: prio, Group: list, Places: []string{list, "Product"},
				Creator: "maya", Description: desc, CreatedAt: now.Add(-5 * age), UpdatedAt: now.Add(-age),
			}
		}
		invoice := task("86b0k2x", "Feat | Billing | Invoice PDFs with the customer's tax ID", "in progress", true, 2, "Billing", 2*time.Hour,
			"Finance needs the customer's tax ID on every invoice PDF.\n\nAcceptance:\n- the tax ID under the billing address\n- left out when the customer has none\n- the PDF snapshot test updated")
		invoice.Due, invoice.Labels = day(1), []string{"backend"}
		subtask := func(id, title, status string, started bool, order float64) tracker.Task {
			t := task(id, title, status, started, 0, "Billing", 3*time.Hour, "Part of CU-86b0k2x: "+invoice.Title+".")
			t.Parent, t.Order = invoice.ID, order
			return t
		}
		return []tracker.Task{
			invoice,
			subtask("86b0k3a", "Store the tax ID on the customer", "in review", true, 1),
			subtask("86b0k3b", "Print it under the billing address", "in progress", true, 2),
			subtask("86b0k3c", "Update the PDF snapshot test", "to do", false, 3),
			task("86b0m4q", "Fix | Billing | Proration is off by a day on plan changes", "to do", false, 1, "Billing", 40*time.Minute,
				"A customer moving plans mid-month is charged one day twice."),
			task("86b0p7r", "Welcome email links to the old docs", "to do", false, 0, "Onboarding", 50*time.Hour,
				"The welcome email still points at docs.acme.dev/v1."),
		}
	}
	task := func(ref, title, state string, started bool, prio int, team, teamName string, age time.Duration, desc string) tracker.Task {
		return tracker.Task{
			Source: tracker.Linear, ID: strings.ToLower(ref), Ref: ref, Title: title, URL: "https://linear.app/acme/issue/" + ref,
			Status: state, Started: started, Priority: prio, Group: team, Places: []string{team, teamName},
			Creator: "leo", Description: desc, CreatedAt: now.Add(-3 * age), UpdatedAt: now.Add(-age),
		}
	}
	keys := task("API-212", "Feat | Auth | Rotate API keys without downtime", "In Progress", true, 2, "API", "Platform", 5*time.Hour,
		"Let a customer hold two active keys for 24 hours while they swap them.\n\n- POST /keys/rotate returns the new key\n- the old key expires after 24h\n- audit log entries for both")
	keys.Labels = []string{"security"}
	return []tracker.Task{
		keys,
		task("WEB-88", "Settings page loses unsaved changes on tab switch", "Todo", false, 3, "WEB", "Web", 26*time.Hour,
			"Switching tabs in Settings drops what you typed. Keep it until you save or leave the page."),
	}
}

// demoTail is the made-up output of agent; issue and task agents show their own work.
func demoTail(agent string) []string {
	switch {
	case strings.HasPrefix(agent, "cu-"), strings.HasPrefix(agent, "lin-"):
		return []string{
			"Read the task in cutie's task file",
			"Branch you/" + strings.TrimPrefix(strings.TrimPrefix(agent, "cu-"), "lin-") + "-task from main",
			"Found the code it touches and the tests around it",
			"Made the change with tests; checks pass",
		}
	case strings.HasPrefix(agent, "iss-"):
		return []string{
			"Read the issue and 4 comments",
			"Branch you/430-search-rate-limit from main",
			"Added a token bucket per API key in search/limit.go",
			"429 with Retry-After; counter search_rejected_total",
			"go test ./search/... ok (1.4s)",
		}
	}
	return []string{
		"Reading the unresolved review threads",
		"Fixing auth/refresh.go: revoke the previous token on rotation",
		"Added TestRefreshReplayRejected",
		"go test ./auth/... ok (2.1s)",
		"Committed 2 changes on the PR branch",
		"Drafting a reply for each thread…",
	}
}

func demoUsage() ([]omp.Limit, usage.Stats, github.RateLimit) {
	now := time.Now()
	limits := []omp.Limit{
		{Window: "5h", Used: 0.42, ResetsAt: now.Add(2*time.Hour + 14*time.Minute)},
		{Window: "7d", Used: 0.63, ResetsAt: now.Add(3*24*time.Hour + 5*time.Hour)},
	}
	hourly := []int64{2, 1, 1, 0, 0, 1, 3, 9, 14, 22, 18, 25, 31, 27, 19, 24, 28, 17, 12, 8, 5, 9, 15, 21}
	for i := range hourly {
		hourly[i] *= 1_000_000
	}
	stats := usage.Stats{
		Cost: 48.2, Tokens: 331_000_000, HourlyTokens: hourly,
		Models:  []usage.Share{{Name: "opus-4", Cost: 41.0}, {Name: "sonnet-4", Cost: 6.7}, {Name: "haiku-4", Cost: 0.5}},
		Folders: []usage.Share{{Name: "api", Cost: 29.4}, {Name: "web", Cost: 12.1}, {Name: "infra", Cost: 6.7}},
	}
	return limits, stats, github.RateLimit{Remaining: 4870, Limit: 5000, ResetAt: now.Add(41 * time.Minute)}
}

func demoGPT() []omp.Account {
	now := time.Now()
	return []omp.Account{{Email: "you@example.com", Plan: "plus", FetchedAt: now, Limits: []omp.Limit{
		{Window: "5h", Used: 0.18, ResetsAt: now.Add(3*time.Hour + 20*time.Minute)},
		{Window: "7d", Used: 0.35, ResetsAt: now.Add(4*24*time.Hour + 2*time.Hour)},
	}}}
}

// demoSystem is a busy 32 GB laptop.
func demoSystem() system.Stats {
	return system.Stats{CPU: 0.37, MemUsed: 21_900 << 20, MemTotal: 32 << 30}
}

func demoEvents() []Event {
	now := time.Now()
	return []Event{
		{At: now.Add(-2 * time.Minute), Kind: EventBad, Text: "new review feedback on api #412", Key: "acme/api#412"},
		{At: now.Add(-6 * time.Minute), Kind: EventBad, Text: "rev-acme_api-409 is waiting for you", Agent: "rev-acme_api-409"},
		{At: now.Add(-11 * time.Minute), Kind: EventGood, Text: "fix-acme_api-418 finished", Agent: "fix-acme_api-418"},
		{At: now.Add(-19 * time.Minute), Kind: EventGood, Text: "web #233 approved", Key: "acme/web#233"},
		{At: now.Add(-25 * time.Minute), Kind: EventInfo, Text: "watchers checked 2 PR(s) · 1 woken"},
	}
}
