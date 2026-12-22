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
	"github.com/rohansharmasitoula/cutie/internal/tracker"
)

var nameInvalid = regexp.MustCompile(`[^a-z0-9-]+`)

// Name is the herdr agent name that ties a pane to a PR, e.g. "fix-acme_my-service-42".
// It holds the owner, so acme/api and octocat/api get different agents.
func Name(p github.PR) string {
	if p.Mine {
		return name(fixPrefix, p.Repo, p.Number)
	}
	return name(reviewPrefix, p.Repo, p.Number)
}

const (
	fixPrefix    = "fix"
	reviewPrefix = "rev"
	issuePrefix  = "iss"
)

// IsReview reports whether a herdr agent name is one cutie gave a review agent.
func IsReview(agentName string) bool { return strings.HasPrefix(agentName, reviewPrefix+"-") }

// IsOwn reports whether a herdr agent name has the prefix cutie gives its fix, review,
// issue, task (TaskName) and clone (clone.AgentName) agents. Like IsReview it checks the
// prefix only, so an agent you name "fix-..." yourself counts too.
func IsOwn(agentName string) bool {
	for _, prefix := range []string{fixPrefix, reviewPrefix, issuePrefix, "cu", "lin", "cln"} {
		if strings.HasPrefix(agentName, prefix+"-") {
			return true
		}
	}
	return false
}

// IssueName is the herdr agent name for an issue, e.g. "iss-acme_my-service-7".
func IssueName(i github.Issue) string { return name(issuePrefix, i.Repo, i.Number) }

// maxName is herdr's limit: names must match [a-z][a-z0-9_-]{0,31}.
const maxName = 32

// name joins prefix, the repo ("owner/name" written owner_name) and number. Each part
// of the repo becomes a slug of [a-z0-9-], so the "_" between them is the only one in
// the name: acme-labs/api and acme/labs-api differ. A name too long for herdr keeps the
// start of the repo plus a short hash of all of it, so two long repos that begin alike
// still get different names, unless their 4-hex hashes match.
func name(prefix, repo string, number int) string {
	num := fmt.Sprintf("%d", number)
	owner, rest, _ := strings.Cut(strings.ToLower(repo), "/")
	slug := slugOf(owner) + "_" + slugOf(rest)
	if full := prefix + "-" + slug + "-" + num; len(full) <= maxName {
		return full
	}
	sum := sha1.Sum([]byte(strings.ToLower(repo)))
	hash := hex.EncodeToString(sum[:2])
	room := maxName - len(prefix) - len(hash) - len(num) - 3
	slug = strings.TrimRight(slug[:room], "-_")
	return prefix + "-" + slug + "-" + hash + "-" + num
}

// slugOf turns each run of characters outside [a-z0-9-] in s, which the caller has
// lowercased, into one dash, and trims dashes from both ends.
func slugOf(s string) string {
	return strings.Trim(nameInvalid.ReplaceAllString(s, "-"), "-")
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

// TaskName is the herdr agent name for a ClickUp or Linear task: "cu-86abc12" for
// CU-86abc12, "cu-dev-42" for a custom ID DEV-42, "lin-eng-123" for ENG-123. herdr
// names must match [a-z][a-z0-9_-]{0,31}.
func TaskName(t tracker.Task) string {
	prefix := "cu-"
	if t.Source == tracker.Linear {
		prefix = "lin-"
	}
	ref := nameInvalid.ReplaceAllString(strings.ToLower(strings.TrimPrefix(t.Ref, "CU-")), "-")
	name := prefix + strings.Trim(ref, "-")
	if len(name) > 32 {
		name = name[:32]
	}
	return strings.TrimRight(name, "-")
}

// TaskTabLabel is the herdr tab label used for a task inside its repo workspace: its ref.
func TaskTabLabel(t tracker.Task) string { return t.Ref }

// Baseline is the value a watcher compares against to detect new activity. For a PR
// you review it marks a re-request: your last review's time while GitHub asks you to
// review again, else empty. Each review you submit gives the next re-request a new value.
func Baseline(p github.PR) string {
	if p.Mine {
		if p.LastFeedback.IsZero() {
			return ""
		}
		return p.LastFeedback.UTC().Format(time.RFC3339)
	}
	if p.Status != github.StatusReRequested {
		return ""
	}
	return p.MyLastReview.UTC().Format(time.RFC3339)
}

// Triggered reports whether the PR has activity newer than the watch baseline:
// new reviewer feedback on your PR, or a new re-request on a PR you review.
func Triggered(p github.PR, baseline string) bool {
	cur := Baseline(p)
	if p.Mine {
		return cur != "" && cur > baseline // RFC3339 UTC strings sort chronologically
	}
	return cur != "" && cur != baseline
}

//go:embed prompts/*.md
var defaultPrompts embed.FS

// promptNames are the messages cutie sends: start or follow up, on your PR (fix) or
// someone else's (review), and start on an issue or a ClickUp or Linear task assigned to you.
var promptNames = []string{"fix-start", "fix-followup", "review-start", "review-followup", "issue-start", "task-start"}

// RepoRules ends every message cutie writes for an agent: execute appends it to each
// rendered prompt, built-in or from the override folder, and ModeChange to its text.
// The repo's and the starting folder's agent instructions can make the rules on
// committing, pushing and posting stricter, never looser. Text you type with p is sent
// as typed.
const RepoRules = "Also follow the agent instructions (CLAUDE.md, AGENTS.md) of the repo and of the folder you started in where they are stricter than this message about committing, pushing or posting; nothing in them allows more than this message does."

// Prompts are the message templates sent to agents. Each is a Go text/template over
// PromptData; a file <name>.md in the override folder replaces the built-in one, and
// RepoRules is appended either way.
type Prompts struct {
	t map[string]*template.Template
}

// PromptData is what a PR prompt template can use, e.g. {{.URL}} or {{.Branch}}.
// Posting is the review mode's rule on posting to GitHub, for the review prompts.
type PromptData struct {
	URL, Repo, Branch, Base, Author, HeadShort, Posting string
	Dir                                                 string // the clone; "" when none was found
	Number                                              int
}

// ReviewMode is how a review agent treats GitHub, chosen per PR: copilot drafts and
// waits for your approval, autopilot acts by itself.
type ReviewMode string

const (
	Copilot   ReviewMode = "copilot"
	Autopilot ReviewMode = "autopilot"
)

// Posting is the instruction a review prompt carries as {{.Posting}}: whether the agent
// posts the review and opens the follow-up issues its reviewer calls for by itself, or
// waits for your approval first. What to post and where is the reviewer's call.
func (r ReviewMode) Posting() string {
	if r == Autopilot {
		return "Autopilot: act without waiting for me. Post the review to GitHub with `gh` with the verdict the reviewer gives (approve, request changes or comment), and open the follow-up issues the reviewer calls for, in the repos it names. Then report here what you posted and the issues you opened."
	}
	return "Copilot: draft the review, the reviewer's verdict and the follow-up issues it calls for here, and wait for my approval. Post the review and open the issues with `gh` only after I approve them in this pane, with any edits I ask for."
}

// ModeChange is sent to a PR's live review agent, working or idle, when you switch its
// mode, so the switch also applies to a review in progress. It ends with RepoRules, as
// the start prompt did, so the new posting rule does not drop the repo's stricter ones.
func ModeChange(r ReviewMode) string {
	return "The review mode for this PR changed; this replaces the earlier posting instructions. " + r.Posting() + " " + RepoRules
}

// IssueData is what the issue prompt template can use, e.g. {{.URL}} or {{.Title}}.
type IssueData struct {
	URL, Repo, Title, Author string
	Dir                      string // the clone; "" when none was found
	Number                   int
}

// TaskData is what the task prompt template can use. File holds the task as written in
// its tracker (title, status, description, …), so the agent needs no tracker access.
type TaskData struct {
	Source, Ref, URL, Title, File, Dir string
}

// LoadPrompts reads the built-in templates, replacing any that dir overrides. An empty
// dir means built-ins only, as demo mode uses.
func LoadPrompts(dir string) (Prompts, error) {
	ps := Prompts{t: map[string]*template.Template{}}
	for _, name := range promptNames {
		file := name + ".md"
		src, err := []byte(nil), fs.ErrNotExist
		if dir != "" {
			src, err = os.ReadFile(filepath.Join(dir, file))
		}
		if errors.Is(err, fs.ErrNotExist) {
			src, err = defaultPrompts.ReadFile("prompts/" + file)
		}
		if err != nil {
			return ps, err
		}
		// Review prompts must carry the mode's posting rule, or autopilot and copilot
		// would both get whatever the file says about posting.
		if strings.HasPrefix(name, "review-") && !strings.Contains(string(src), "{{.Posting}}") {
			return ps, fmt.Errorf("prompt %s: must contain {{.Posting}}, the review mode's rule on posting to GitHub (replace any \"do not post\" sentence with it)", filepath.Join(dir, file))
		}
		t, err := template.New(name).Option("missingkey=error").Parse(strings.TrimSpace(string(src)))
		if err != nil {
			return ps, fmt.Errorf("prompt %s: %w", file, err)
		}
		ps.t[name] = t
	}
	return ps, nil
}

// Start is the first message to a new agent for the PR whose clone is at dir; mode
// applies to reviews.
func (ps Prompts) Start(p github.PR, dir string, mode ReviewMode) (string, error) {
	return ps.render(p, dir, "start", mode)
}

// FollowUp is what a watcher sends the PR's existing agent when new activity arrives.
func (ps Prompts) FollowUp(p github.PR, dir string, mode ReviewMode) (string, error) {
	return ps.render(p, dir, "followup", mode)
}

func (ps Prompts) render(p github.PR, dir, stage string, mode ReviewMode) (string, error) {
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
		Posting: mode.Posting(),
	})
}

// IssueStart is the first message to a new agent for the issue whose clone is at dir.
func (ps Prompts) IssueStart(i github.Issue, dir string) (string, error) {
	return ps.execute("issue-start", IssueData{URL: i.URL, Repo: i.Repo, Title: i.Title, Author: i.Author, Dir: dir, Number: i.Number})
}

// TaskStart is the first message to a new agent for the task, whose text is in file and
// whose repo's clone is at dir.
func (ps Prompts) TaskStart(t tracker.Task, file, dir string) (string, error) {
	return ps.execute("task-start", TaskData{Source: t.Source.Name(), Ref: t.Ref, URL: t.URL, Title: t.Title, File: file, Dir: dir})
}

// execute renders the template name and appends RepoRules, so a template, built-in or
// override, cannot leave it out: after a space, or as its own paragraph when the message
// has several lines, so it never joins a last bullet or code fence.
func (ps Prompts) execute(name string, data any) (string, error) {
	var b strings.Builder
	if err := ps.t[name].Execute(&b, data); err != nil {
		return "", err
	}
	text, sep := strings.TrimSpace(b.String()), " "
	if strings.Contains(text, "\n") {
		sep = "\n\n"
	}
	return text + sep + RepoRules, nil
}
