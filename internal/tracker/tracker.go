// Package tracker loads the open tasks assigned to you in ClickUp and Linear, so cutie
// can list them and start agents on them like GitHub issues.
package tracker

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Source is the tracker a task comes from.
type Source string

const (
	ClickUp Source = "clickup"
	Linear  Source = "linear"
)

// Name is the tracker's name as people write it.
func (s Source) Name() string {
	if s == ClickUp {
		return "ClickUp"
	}
	return "Linear"
}

// Task is an open task assigned to you.
type Task struct {
	Source Source
	ID     string // the tracker's own ID
	// Ref is what people call the task and what links a branch to it: Linear's
	// identifier (ENG-123), or ClickUp's custom task ID, else CU-<id>.
	Ref    string
	Title  string
	URL    string
	Status string // the tracker's status name, e.g. "in progress"
	// Started is true once work began (Linear "started", any ClickUp status between
	// the first one and done); false while it is still to do.
	Started bool
	// Priority is 1 urgent, 2 high, 3 normal, 4 low, 0 none, in both trackers.
	Priority int
	// Group is where the task lives, which the tab groups by: the Linear team key or
	// the ClickUp list name.
	Group string
	// Places are the names CUTIE_REPO_MAP can match, most specific first: the Linear
	// project, team key and team name; the ClickUp list, folder and space IDs and names.
	Places      []string
	Labels      []string
	Creator     string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Due         time.Time // zero when there is no due date
	// Parent is the ID of the task this one is a subtask (sub-issue) of; "" at the top.
	Parent string
	// Order is the tracker's own order among sibling subtasks, lowest first.
	Order float64
}

// Key identifies a task across refreshes and trackers.
func (t Task) Key() string { return string(t.Source) + ":" + t.ID }

// PriorityLabel is "urgent", "high", "normal", "low" or "".
func (t Task) PriorityLabel() string {
	if t.Priority < 1 || t.Priority > 4 {
		return ""
	}
	return [...]string{"urgent", "high", "normal", "low"}[t.Priority-1]
}

// Markdown is the task as the file an agent reads before working on it.
func (t Task) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s: %s\n\n", t.Ref, t.Title)
	line := func(label, value string) {
		if value != "" {
			fmt.Fprintf(&b, "- %s: %s\n", label, value)
		}
	}
	line("Tracker", t.Source.Name())
	line("URL", t.URL)
	line("Status", t.Status)
	line("Priority", t.PriorityLabel())
	line("In", t.Group)
	line("Labels", strings.Join(t.Labels, ", "))
	if !t.Due.IsZero() {
		line("Due", t.Due.Format(time.DateOnly))
	}
	line("Created by", t.Creator)
	desc := strings.TrimSpace(strings.ReplaceAll(t.Description, "\r", ""))
	if desc == "" {
		desc = "(no description)"
	}
	fmt.Fprintf(&b, "\n## Description\n\n%s\n", desc)
	return b.String()
}

// Fetcher loads the tasks of one tracker.
type Fetcher interface {
	Tasks() ([]Task, error)
}

// httpTimeout bounds each request, so a hung tracker never stalls its tab.
const httpTimeout = 20 * time.Second

// call sends a request with the tracker's key and decodes a 2xx JSON answer into out.
// Any other status becomes an error carrying the tracker's own message.
func call(c *http.Client, src Source, method, url, auth string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", src.Name(), err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("%s: %w", src.Name(), err)
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s: %s%s", src.Name(), resp.Status, apiMessage(raw))
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s: unexpected answer: %w", src.Name(), err)
	}
	return nil
}

// apiMessage is the error text in a ClickUp ({"err": …}) or Linear ({"errors": [{"message": …}]})
// error body, as ": text", or "".
func apiMessage(raw []byte) string {
	var e struct {
		Err    string `json:"err"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return ""
	}
	msgs := []string{}
	if e.Err != "" {
		msgs = append(msgs, e.Err)
	}
	for _, x := range e.Errors {
		msgs = append(msgs, x.Message)
	}
	if len(msgs) == 0 {
		return ""
	}
	return ": " + strings.Join(msgs, "; ")
}
