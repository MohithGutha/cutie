// Package agents decides how cutie names, starts, prompts and wakes the agent that
// works on a PR or an issue.
package agents

import (
	"crypto/sha1"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/github"
)

var nameInvalid = regexp.MustCompile(`[^a-z0-9-]+`)

// Name is the herdr agent name that ties a pane to a PR, e.g. "fix-acme-my-service-42".
// It holds the owner, so same-named repos of different owners never share an agent.
func Name(p github.PR) string {
	if p.Mine {
		return name("fix", p.Repo, p.Number)
	}
	return name("rev", p.Repo, p.Number)
}

// IssueName is the herdr agent name for an issue, e.g. "iss-acme-my-service-7".
func IssueName(i github.Issue) string { return name("iss", i.Repo, i.Number) }

// maxName is herdr's limit: names must match [a-z][a-z0-9_-]{0,31}.
const maxName = 32

// name joins prefix, the repo ("owner/name" written owner-name) and number. A name too
// long for herdr keeps the start of the repo plus a short hash of all of it, so two
// long repos that begin alike still get different names.
func name(prefix, repo string, number int) string {
	num := fmt.Sprintf("%d", number)
	slug := strings.Trim(nameInvalid.ReplaceAllString(strings.ToLower(repo), "-"), "-")
	if full := prefix + "-" + slug + "-" + num; len(full) <= maxName {
		return full
	}
	sum := sha1.Sum([]byte(strings.ToLower(repo)))
	hash := hex.EncodeToString(sum[:2])
	room := maxName - len(prefix) - len(hash) - len(num) - 3
	slug = strings.TrimRight(slug[:room], "-")
	return prefix + "-" + slug + "-" + hash + "-" + num
}

// TabLabel is the herdr tab label used for a PR inside its repo workspace.
func TabLabel(p github.PR) string {
	if p.Mine {
		return fmt.Sprintf("fix #%d", p.Number)
	}
	return fmt.Sprintf("review #%d", p.Number)
}

// IssueTabLabel is the herdr tab label used for an issue inside its repo workspace.
func IssueTabLabel(i github.Issue) string { return fmt.Sprintf("issue #%d", i.Number) }

// Baseline is the value a watcher compares against to detect new activity.
func Baseline(p github.PR) string {
	if p.Mine {
		if p.LastFeedback.IsZero() {
			return ""
		}
		return p.LastFeedback.UTC().Format(time.RFC3339)
	}
	return p.HeadOID
}

// Triggered reports whether the PR has activity newer than the watch baseline:
// new reviewer feedback on your PR, or new commits on a PR you review.
func Triggered(p github.PR, baseline string) bool {
	cur := Baseline(p)
	if p.Mine {
		return cur != "" && cur > baseline // RFC3339 UTC strings sort chronologically
	}
	return cur != baseline
}

//go:embed prompts/*.md
var defaultPrompts embed.FS

// promptNames are the messages cutie sends: start or follow up, on your PR (fix) or
// someone else's (review), and start on an issue assigned to you.
var promptNames = []string{"fix-start", "fix-followup", "review-start", "review-followup", "issue-start"}

// Prompts are the message templates sent to agents. Each is a Go text/template over
// PromptData; a file <name>.md in the override folder replaces the built-in one.
type Prompts struct {
	t map[string]*template.Template
}

// PromptData is what a PR prompt template can use, e.g. {{.URL}} or {{.Branch}}.
type PromptData struct {
	URL, Repo, Branch, Base, Author, HeadShort string
	Dir                                        string // the clone; "" when none was found
	Number                                     int
}

// IssueData is what the issue prompt template can use, e.g. {{.URL}} or {{.Title}}.
type IssueData struct {
	URL, Repo, Title, Author string
	Dir                      string // the clone; "" when none was found
	Number                   int
}

// LoadPrompts reads the built-in templates, replacing any that dir overrides.
func LoadPrompts(dir string) (Prompts, error) {
	ps := Prompts{t: map[string]*template.Template{}}
	for _, name := range promptNames {
		file := name + ".md"
		src, err := os.ReadFile(filepath.Join(dir, file))
		if errors.Is(err, fs.ErrNotExist) {
			src, err = defaultPrompts.ReadFile("prompts/" + file)
		}
		if err != nil {
			return ps, err
		}
		t, err := template.New(name).Option("missingkey=error").Parse(strings.TrimSpace(string(src)))
		if err != nil {
			return ps, fmt.Errorf("prompt %s: %w", file, err)
		}
		ps.t[name] = t
	}
	return ps, nil
}

// Start is the first message to a new agent for the PR whose clone is at dir.
func (ps Prompts) Start(p github.PR, dir string) (string, error) { return ps.render(p, dir, "start") }

// FollowUp is what a watcher sends the PR's existing agent when new activity arrives.
func (ps Prompts) FollowUp(p github.PR, dir string) (string, error) {
	return ps.render(p, dir, "followup")
}

func (ps Prompts) render(p github.PR, dir, stage string) (string, error) {
	side := "review"
	if p.Mine {
		side = "fix"
	}
	head := p.HeadOID
	if len(head) > 7 {
		head = head[:7]
	}
	return ps.execute(side+"-"+stage, PromptData{
		URL: p.URL, Repo: p.Repo, Branch: p.Branch, Base: p.Base, Author: p.Author, HeadShort: head, Dir: dir, Number: p.Number,
	})
}

// IssueStart is the first message to a new agent for the issue whose clone is at dir.
func (ps Prompts) IssueStart(i github.Issue, dir string) (string, error) {
	return ps.execute("issue-start", IssueData{URL: i.URL, Repo: i.Repo, Title: i.Title, Author: i.Author, Dir: dir, Number: i.Number})
}

func (ps Prompts) execute(name string, data any) (string, error) {
	var b strings.Builder
	err := ps.t[name].Execute(&b, data)
	return b.String(), err
}
