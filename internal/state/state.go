// Package state keeps cutie's files: watched PRs, the review queue and the PRs put first
// in it, the review requests already listed, review modes and panel sizes.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Watches maps PR key → baseline. For your PRs the baseline is the newest feedback
// time already handed to an agent; for review PRs it is the head commit already reviewed.
type Watches map[string]string

// Dir is cutie's folder for state and prompt overrides, e.g. ~/Library/Application Support/cutie.
func Dir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(dir, "cutie")
}

func statePath(name string) string { return filepath.Join(Dir(), name) }

// loadState decodes a state file into v; a missing file leaves v unchanged.
func loadState(name string, v any) error {
	b, err := os.ReadFile(statePath(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", statePath(name), err)
	}
	return nil
}

func saveState(name string, v any) error {
	p := statePath(name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

func LoadWatches() (Watches, error) {
	w := Watches{}
	return w, loadState("watches.json", &w)
}

func (w Watches) Save() error { return saveState("watches.json", w) }

// Queue is the PR keys waiting for a review agent, first in line first.
type Queue []string

func LoadQueue() (Queue, error) {
	var q Queue
	return q, loadState("queue.json", &q)
}

func (q Queue) Save() error { return saveState("queue.json", q) }

// QueueFront is the review PR keys put first in the review queue, with < on the first
// one or by moving a review up past one put first. They stay ahead of reviews.priority
// PRs until their review starts, they leave the queue, or > moves them past a review
// that is not put first.
type QueueFront map[string]bool

func LoadQueueFront() (QueueFront, error) {
	f := QueueFront{}
	return f, loadState("queue-front.json", &f)
}

func (f QueueFront) Save() error { return saveState("queue-front.json", f) }

// SeenReviews is the review requests cutie has listed, under the account (Login) and
// search scope (Scope) it listed them for; reviews.auto_queue queues only requests it
// does not hold. Reviews is nil until cutie has listed anything, so a missing file loads
// as a record of nothing.
type SeenReviews struct {
	Login   string          `json:"login"`
	Scope   string          `json:"scope"`
	Reviews map[string]Seen `json:"reviews"`
}

// Seen is one listed review request. Request is the PR's watch baseline when it was
// listed, so a re-request reads as a new request. Missing is when the PR stopped being
// listed, zero while it is listed.
type Seen struct {
	Request string    `json:"request"`
	Missing time.Time `json:"missing,omitzero"`
}

func LoadSeenReviews() (SeenReviews, error) {
	var s SeenReviews
	return s, loadState("seen-reviews.json", &s)
}

func (s SeenReviews) Save() error { return saveState("seen-reviews.json", s) }

// Modes maps a review PR's key → its review mode ("autopilot"); PRs not listed use copilot.
type Modes map[string]string

func LoadModes() (Modes, error) {
	m := Modes{}
	return m, loadState("modes.json", &m)
}

func (m Modes) Save() error { return saveState("modes.json", m) }

// Sizes are the panel proportions set by dragging their borders.
type Sizes struct {
	List   float64 `json:"list_height"`  // list height, fraction of the main area
	Detail float64 `json:"detail_width"` // detail width, fraction of the screen
	Agents float64 `json:"agents_width"` // agents width, fraction of what is right of the detail
}

func DefaultSizes() Sizes { return Sizes{List: 0.6, Detail: 0.5, Agents: 0.5} }

func LoadSizes() (Sizes, error) {
	s := DefaultSizes()
	return s, loadState("sizes.json", &s)
}

func (s Sizes) Save() error { return saveState("sizes.json", s) }
