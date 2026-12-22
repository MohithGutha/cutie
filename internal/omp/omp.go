// Package omp reads usage from omp: Claude and GPT plan windows, 24h stats and per-session cost.
package omp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"github.com/rohansharmasitoula/cutie/internal/usage"
	"github.com/rohansharmasitoula/cutie/internal/utils"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Limit is one plan window (5 hour or 7 day) from `omp usage`.
type Limit struct {
	Window   string // "5h", "7d"
	Used     float64
	ResetsAt time.Time // zero when not reported
}

// Account is one logged-in GPT account and its plan windows.
type Account struct {
	Email     string
	Plan      string // "plus", "team", …; "" when not reported
	FetchedAt time.Time
	Limits    []Limit
}

// report is one account in `omp usage --json`.
type report struct {
	FetchedAt int64 `json:"fetchedAt"`
	Metadata  struct {
		Email    string `json:"email"`
		PlanType string `json:"planType"`
	} `json:"metadata"`
	Limits []reportLimit `json:"limits"`
}

type reportLimit struct {
	ID    string `json:"id"`
	Scope struct {
		Shared bool `json:"shared"` // counts every model, not one model's own window
	} `json:"scope"`
	Window struct {
		ID       string `json:"id"`
		ResetsAt int64  `json:"resetsAt"`
	} `json:"window"`
	Amount struct {
		UsedFraction *float64 `json:"usedFraction"`
	} `json:"amount"`
}

// limit converts a window; ok is false when its use was not reported. omp keeps each
// account's last report, which can be hours old; a window whose reset time has passed
// since then has started over, so it counts as unused.
func (l reportLimit) limit(now time.Time) (lim Limit, ok bool) {
	if l.Amount.UsedFraction == nil {
		return Limit{}, false
	}
	lim = Limit{Window: l.Window.ID, Used: *l.Amount.UsedFraction}
	if l.Window.ResetsAt > 0 {
		lim.ResetsAt = time.UnixMilli(l.Window.ResetsAt)
		if now.After(lim.ResetsAt) {
			lim.Used = 0
		}
	}
	return lim, true
}

func fetchReports(provider string) ([]report, error) {
	var resp struct {
		Reports []report `json:"reports"`
	}
	err := utils.RunJSON(&resp, "omp", "usage", "--json", "-p", provider)
	return resp.Reports, err
}

// FetchLimits reads the Anthropic plan windows that every Claude model shares, one set
// per logged-in account.
func FetchLimits() ([]Limit, error) {
	reports, err := fetchReports("anthropic")
	if err != nil {
		return nil, err
	}
	var limits []Limit
	for _, r := range reports {
		for _, l := range r.Limits {
			if l.ID != "anthropic:"+l.Window.ID { // skip per-model windows like anthropic:7d:fable
				continue
			}
			if lim, ok := l.limit(time.Now()); ok {
				limits = append(limits, lim)
			}
		}
	}
	return limits, nil
}

// FetchGPT reads the ChatGPT accounts logged in to omp; none is not an error.
func FetchGPT() ([]Account, error) {
	reports, err := fetchReports("openai-codex")
	return gptAccounts(reports, time.Now()), err
}

func gptAccounts(reports []report, now time.Time) []Account {
	var out []Account
	for _, r := range reports {
		a := Account{Email: r.Metadata.Email, Plan: r.Metadata.PlanType}
		if r.FetchedAt > 0 {
			a.FetchedAt = time.UnixMilli(r.FetchedAt)
		}
		for _, l := range r.Limits {
			if lim, ok := l.limit(now); ok && l.Scope.Shared {
				a.Limits = append(a.Limits, lim)
			}
		}
		out = append(out, a)
	}
	return out
}

// FetchStats runs `omp stats --json`, which first syncs new session files (a few seconds).
// Spend per folder is named relative to the closest of roots.
func FetchStats(roots []string) (usage.Stats, error) {
	var resp struct {
		Overall struct {
			TotalCost float64 `json:"totalCost"`
		} `json:"overall"`
		TimeSeries []struct {
			Timestamp int64   `json:"timestamp"`
			Tokens    int64   `json:"tokens"`
			Cost      float64 `json:"cost"`
		} `json:"timeSeries"`
		ByModel []struct {
			Model     string  `json:"model"`
			TotalCost float64 `json:"totalCost"`
		} `json:"byModel"`
		ByFolder []struct {
			Folder    string  `json:"folder"`
			TotalCost float64 `json:"totalCost"`
		} `json:"byFolder"`
	}
	if err := utils.RunJSON(&resp, "omp", "stats", "--json"); err != nil {
		return usage.Stats{}, err
	}
	s := usage.Stats{Cost: resp.Overall.TotalCost}
	sort.Slice(resp.TimeSeries, func(i, j int) bool { return resp.TimeSeries[i].Timestamp < resp.TimeSeries[j].Timestamp })
	for _, t := range resp.TimeSeries {
		s.HourlyTokens = append(s.HourlyTokens, t.Tokens)
		s.Tokens += t.Tokens
	}
	for _, m := range resp.ByModel {
		s.Models = append(s.Models, usage.Share{Name: strings.TrimPrefix(m.Model, "claude-"), Cost: m.TotalCost})
	}
	for _, f := range resp.ByFolder {
		s.Folders = append(s.Folders, usage.Share{Name: folderName(f.Folder, roots), Cost: f.TotalCost})
	}
	byCost := func(xs []usage.Share) { sort.Slice(xs, func(i, j int) bool { return xs[i].Cost > xs[j].Cost }) }
	byCost(s.Models)
	byCost(s.Folders)
	return s, nil
}

// folderName shortens omp's session folder name to the part below the longest of roots
// it falls under; the root itself is named by its last element.
func folderName(folder string, roots []string) string {
	best, base := "", ""
	for _, root := range roots {
		prefix := sessionFolderPrefix(root)
		if (folder == prefix || strings.HasPrefix(folder, prefix+"-")) && len(prefix) > len(best) {
			best, base = prefix, filepath.Base(root)
		}
	}
	name := strings.TrimPrefix(folder, best)
	if best != "" && name == "" {
		name = base
	}
	return strings.Trim(name, "-")
}

// sessionFolderPrefix is how omp names the session folder of root: the path below
// $HOME with "/" turned into "-", e.g. ~/Development/work → "-Development-work".
func sessionFolderPrefix(root string) string {
	home, _ := os.UserHomeDir()
	rel, err := filepath.Rel(home, root)
	if err != nil {
		rel = root
	}
	return "-" + strings.ReplaceAll(rel, string(filepath.Separator), "-")
}

// CostMeter sums the cost of omp sessions, including every nested subagent session,
// reading each file only from where it stopped last time.
type CostMeter struct {
	files map[string]*fileCost
}

type fileCost struct {
	offset int64
	cost   float64
}

func NewCostMeter() *CostMeter { return &CostMeter{files: map[string]*fileCost{}} }

// SessionCost is the total cost of the session at path (…/x.jsonl) and of the subagent
// sessions omp stores under the sibling folder …/x/.
func (c *CostMeter) SessionCost(path string) (float64, error) {
	paths := []string{path}
	dir := strings.TrimSuffix(path, ".jsonl")
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir && os.IsNotExist(err) {
				return filepath.SkipDir
			}
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".jsonl") {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	total := 0.0
	for _, p := range paths {
		v, err := c.fileTotal(p)
		if err != nil {
			return 0, err
		}
		total += v
	}
	return total, nil
}

type usageLine struct {
	Type    string     `json:"type"`
	Usage   *costUsage `json:"usage"`
	Message *struct {
		Role  string     `json:"role"`
		Usage *costUsage `json:"usage"`
	} `json:"message"`
}

// costUsage is the part of an omp usage record cutie reads.
type costUsage struct {
	Cost struct {
		Total float64 `json:"total"`
	} `json:"cost"`
}

func (c *CostMeter) fileTotal(path string) (float64, error) {
	fc := c.files[path]
	if fc == nil {
		fc = &fileCost{}
		c.files[path] = fc
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	// Read on from where the last call stopped; a section reader has no seek to fail.
	r := bufio.NewReaderSize(io.NewSectionReader(f, fc.offset, 1<<62), 256*1024)
	for {
		line, err := r.ReadBytes('\n')
		if err == io.EOF {
			break // a partial last line is read again next time, once complete
		}
		if err != nil {
			return 0, err
		}
		fc.offset += int64(len(line))
		// Cheap filter: only lines that carry usage are decoded.
		if !bytes.Contains(line, []byte(`"usage"`)) {
			continue
		}
		var ul usageLine
		if json.Unmarshal(line, &ul) != nil {
			continue
		}
		switch {
		case ul.Type == "model_usage" && ul.Usage != nil:
			fc.cost += ul.Usage.Cost.Total
		case ul.Type == "message" && ul.Message != nil && ul.Message.Role == "assistant" && ul.Message.Usage != nil:
			fc.cost += ul.Message.Usage.Cost.Total
		}
	}
	return fc.cost, nil
}
