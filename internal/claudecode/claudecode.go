// Package claudecode reads token usage from Claude Code's own session logs, for the
// 24-hour usage panel and for each Claude agent. The logs carry tokens, not prices, so
// everything here is in tokens.
package claudecode

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/usage"
)

// Dir is where Claude Code keeps its session logs: $CLAUDE_CONFIG_DIR/projects when that
// is set, else ~/.claude/projects.
func Dir() (string, error) {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "projects"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "projects"), nil
}

// Reader sums Claude Code's logs. It reads each log only from where it stopped the last
// time, and a response that several lines repeat is counted once while its id is
// remembered (Stats forgets those older than 24 hours). It is safe for concurrent use,
// so the usage panel and the agent list can share one.
type Reader struct {
	dir   string
	roots []string

	mu      sync.Mutex
	offsets map[string]int64     // log path → bytes read
	totals  map[string]int64     // log path → tokens counted in it
	seen    map[string]time.Time // message id + request id already counted → response time
	recent  []entry              // responses of the last 24 hours, kept for the panel
}

type entry struct {
	at     time.Time
	tokens int64
	model  string
	cwd    string
}

// NewReader reads the logs under dir; roots name the panel's folders (see folderOf).
func NewReader(dir string, roots []string) *Reader {
	return &Reader{dir: dir, roots: roots, offsets: map[string]int64{}, totals: map[string]int64{}, seen: map[string]time.Time{}}
}

// line is the part of a log line cutie reads: an assistant response and what it used.
type line struct {
	Timestamp time.Time `json:"timestamp"`
	RequestID string    `json:"requestId"`
	Cwd       string    `json:"cwd"`
	Message   *struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		Role  string `json:"role"`
		Usage *struct {
			Input      int64 `json:"input_tokens"`
			Output     int64 `json:"output_tokens"`
			CacheWrite int64 `json:"cache_creation_input_tokens"`
			CacheRead  int64 `json:"cache_read_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

// Stats is the last 24 hours before now: tokens in total, per hour, per model and per
// folder. Cost is -1: the logs have no prices.
func (r *Reader) Stats(now time.Time) (usage.Stats, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cutoff := now.Add(-24 * time.Hour)
	err := filepath.WalkDir(r.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".jsonl") {
			return nil
		}
		// A log untouched for a day has nothing recent; one removed during the walk
		// (Info fails) has nothing left to read.
		if info, err := d.Info(); err != nil || info.ModTime().Before(cutoff) {
			return nil
		}
		return r.read(p)
	})
	if err != nil {
		return usage.Stats{}, err
	}

	keep := r.recent[:0]
	for _, e := range r.recent {
		if !e.at.Before(cutoff) {
			keep = append(keep, e)
		}
	}
	r.recent = keep
	for key, at := range r.seen {
		if at.Before(cutoff) {
			delete(r.seen, key)
		}
	}

	s := usage.Stats{Cost: -1, HourlyTokens: make([]int64, 24)}
	models, folders := map[string]int64{}, map[string]int64{}
	for _, e := range r.recent {
		s.Tokens += e.tokens
		s.HourlyTokens[min(int(e.at.Sub(cutoff)/time.Hour), 23)] += e.tokens
		models[strings.TrimPrefix(e.model, "claude-")] += e.tokens
		folders[folderOf(e.cwd, r.roots)] += e.tokens
	}
	s.Models, s.Folders = shares(models), shares(folders)
	return s, nil
}

// shares lists counts by name, most tokens first (then by name, so the order is stable).
func shares(counts map[string]int64) []usage.Share {
	out := make([]usage.Share, 0, len(counts))
	for name, n := range counts {
		out = append(out, usage.Share{Name: name, Cost: -1, Tokens: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tokens != out[j].Tokens {
			return out[i].Tokens > out[j].Tokens
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// folderOf names the folder a session ran in: the first folder below the closest of
// roots, a root by its own name, and anything else by its last element.
func folderOf(cwd string, roots []string) string {
	best := ""
	for _, root := range roots {
		if (cwd == root || strings.HasPrefix(cwd, root+string(filepath.Separator))) && len(root) > len(best) {
			best = root
		}
	}
	if best == "" || cwd == best {
		return filepath.Base(cwd)
	}
	rel := strings.TrimPrefix(cwd, best+string(filepath.Separator))
	return strings.Split(rel, string(filepath.Separator))[0]
}

var sessionID = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

// SessionTokens is every token the session has used, its subagents included: its log is
// <project>/<id>.jsonl and its subagents' logs sit in <project>/<id>/.
func (r *Reader) SessionTokens(id string) (int64, error) {
	if !sessionID.MatchString(id) {
		return 0, fmt.Errorf("not a Claude Code session id: %q", id)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var logs []string
	projects, _ := os.ReadDir(r.dir) // a missing folder lists nothing, reported below
	for _, d := range projects {
		if p := filepath.Join(r.dir, d.Name(), id+".jsonl"); d.IsDir() && exists(p) {
			logs = append(logs, p)
		}
	}
	if len(logs) == 0 {
		return 0, fmt.Errorf("no log for Claude Code session %s", id)
	}
	var total int64
	for _, log := range logs {
		paths := []string{log}
		_ = filepath.WalkDir(strings.TrimSuffix(log, ".jsonl"), func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".jsonl") {
				paths = append(paths, p)
			}
			return nil // a session without subagents has no folder; that is fine
		})
		for _, p := range paths {
			if err := r.read(p); err != nil {
				return 0, err
			}
			total += r.totals[p]
		}
	}
	return total, nil
}

// read counts the responses added to the log at path since the last read. A half-written
// last line is left for the next read. Callers hold r.mu.
func (r *Reader) read(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	off := r.offsets[path]
	br := bufio.NewReaderSize(io.NewSectionReader(f, off, 1<<62), 256*1024)
	for {
		raw, err := br.ReadBytes('\n')
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		off += int64(len(raw))
		if !bytes.Contains(raw, []byte(`"usage"`)) {
			continue // most lines are not responses; skip them without decoding
		}
		var l line
		if json.Unmarshal(raw, &l) != nil || l.Message == nil || l.Message.Role != "assistant" || l.Message.Usage == nil {
			continue
		}
		key := l.Message.ID + "/" + l.RequestID
		if _, ok := r.seen[key]; ok {
			continue
		}
		r.seen[key] = l.Timestamp
		u := l.Message.Usage
		n := u.Input + u.Output + u.CacheWrite + u.CacheRead
		r.totals[path] += n
		r.recent = append(r.recent, entry{at: l.Timestamp, tokens: n, model: l.Message.Model, cwd: l.Cwd})
	}
	r.offsets[path] = off
	return nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
