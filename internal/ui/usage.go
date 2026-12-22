package ui

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/codexusage"
	"github.com/rohansharmasitoula/cutie/internal/omp"
	"github.com/rohansharmasitoula/cutie/internal/utils"
)

// fetchGPT reads the ChatGPT accounts logged in to omp. Without one it asks the Codex
// CLI, which has its own login.
func fetchGPT(hasOmp bool) ([]omp.Account, error) {
	if hasOmp {
		if accounts, err := omp.FetchGPT(); err != nil || len(accounts) > 0 {
			return accounts, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	u, err := codexusage.Fetch(ctx, "")
	switch {
	case errors.Is(err, codexusage.ErrUnavailable), errors.Is(err, codexusage.ErrNotAuthenticated):
		return nil, errors.New("not signed in: use /login in omp, or `codex login`")
	case err != nil:
		return nil, err
	}
	return []omp.Account{codexAccount(*u, time.Now())}, nil
}

// codexAccount is the Codex CLI's answer in the shape omp reports.
func codexAccount(u codexusage.Usage, now time.Time) omp.Account {
	a := omp.Account{Plan: u.Default.PlanType, FetchedAt: now}
	for _, w := range []*codexusage.Window{u.Default.Primary, u.Default.Secondary} {
		if w == nil {
			continue
		}
		label := "limit"
		if h := int(w.WindowDuration.Hours()); h > 0 && h%24 == 0 {
			label = fmt.Sprintf("%dd", h/24)
		} else if h > 0 {
			label = fmt.Sprintf("%dh", h)
		}
		a.Limits = append(a.Limits, omp.Limit{Window: label, Used: float64(w.UsedPercent) / 100, ResetsAt: w.ResetsAt})
	}
	return a
}

// limitRow is a plan window: its name, meter, use and time to reset.
func limitRow(l omp.Limit, w int) string {
	row := fmt.Sprintf("%-3s%s %s", l.Window, bar(l.Used, max(w-20, 6)), fg(usageColor(l.Used), fmt.Sprintf("%3.0f%%", l.Used*100)))
	if !l.ResetsAt.IsZero() {
		row += " " + dim.Render("↺"+utils.Until(l.ResetsAt))
	}
	return row
}

func (m model) gptLines(w int) []string {
	title := bold.Render("GPT")
	if len(m.gpt) == 1 && m.gpt[0].Plan != "" {
		title += dim.Render(" · " + m.gpt[0].Plan)
	}
	l := []string{title}
	switch {
	case m.gptErr != "" && len(m.gpt) > 0:
		l = append(l, bad.Render("old: "+m.gptErr))
	case m.gptErr != "":
		return append(l, dim.Render(m.gptErr))
	case !m.gptLoaded:
		return append(l, dim.Render("plan limits loading…"))
	}
	for _, a := range m.gpt {
		if len(m.gpt) > 1 {
			l = append(l, dim.Render(a.Email+" · "+a.Plan))
		}
		if len(a.Limits) == 0 {
			l = append(l, dim.Render("no plan limits reported"))
		}
		if !a.FetchedAt.IsZero() && time.Since(a.FetchedAt) > 10*time.Minute {
			l = append(l, dim.Render("reported "+utils.Ago(a.FetchedAt)+" ago"))
		}
		for _, lim := range a.Limits {
			l = append(l, limitRow(lim, w))
		}
	}
	return l
}
