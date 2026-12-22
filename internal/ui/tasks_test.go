package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/tracker"
)

// taskModel is the demo dashboard on a task tab, with the demo's PRs (whose repos the
// picker offers) and tasks loaded. Task files go to a temporary folder.
func taskModel(t *testing.T, cfg config.Config, tab int) model {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	ps, err := agents.LoadPrompts("")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Demo = true
	m := newModel(cfg, ps, nil, nil, nil, nil, state.DefaultSizes(), state.SeenReviews{})
	m.mine, m.review = demoPRs()
	m.tasks[tracker.ClickUp] = demoTasks(tracker.ClickUp)
	m.tasks[tracker.Linear] = demoTasks(tracker.Linear)
	m.tab, m.grouped = tab, false
	return m
}

func press(t *testing.T, m model, keys ...string) (model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		}
		var next tea.Model
		next, cmd = m.Update(msg)
		m = next.(model)
	}
	return m, cmd
}

// started runs the start command and returns its outcome.
func started(t *testing.T, cmd tea.Cmd) dispatchMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("no start command")
	}
	d, ok := cmd().(dispatchMsg)
	if !ok {
		t.Fatalf("start returned %T, want dispatchMsg", cmd())
	}
	if d.err != nil {
		t.Fatalf("start failed: %v", d.err)
	}
	return d
}

func TestEnterOnAnUnmappedTaskAsksForTheRepo(t *testing.T) {
	m := taskModel(t, config.Config{ClickUp: true}, tabClickUp)
	// Urgent first: the proration task in the Billing list, which no mapping covers.
	if got := m.selectedItem().task.Ref; got != "CU-86b0m4q" {
		t.Fatalf("first row %s, want the urgent CU-86b0m4q", got)
	}

	m, _ = press(t, m, "enter")
	if m.mode != inputRepo || m.pick == nil {
		t.Fatal("enter did not open the repo picker")
	}
	m, cmd := press(t, m, "w", "e", "enter") // narrows api, infra, web to web
	if d := started(t, cmd); d.note != "started cu-86b0m4q in web" {
		t.Errorf("note = %q, want the agent started in web", d.note)
	}
	if m.mode != inputNone || !m.inflight["clickup:86b0m4q"] {
		t.Errorf("after picking: mode %v, inflight %v; want the picker closed and the start running", m.mode, m.inflight)
	}

	// The next Billing task offers web first; esc starts nothing.
	m, _ = press(t, m, "down", "enter")
	if m.pick == nil || m.pick.task.Ref != "CU-86b0k2x" {
		t.Fatal("enter on the second Billing task did not open the picker")
	}
	if got := m.pick.matches("")[m.pick.sel]; got != "web" {
		t.Errorf("picker offers %s first, want web, picked last time for Billing", got)
	}
	m, cmd = press(t, m, "esc")
	if m.mode != inputNone || m.inflight["clickup:86b0k2x"] || cmd != nil {
		t.Error("esc should close the picker without starting anything")
	}
}

func TestEnterOnAMappedTaskStartsAtOnce(t *testing.T) {
	m := taskModel(t, config.Config{Linear: true, RepoMap: map[string]string{"api": "api"}}, tabLinear)
	m, cmd := press(t, m, "enter") // API-212, team API
	if m.mode == inputRepo {
		t.Fatal("a mapped task opened the picker")
	}
	if d := started(t, cmd); d.note != "started lin-api-212 in api" {
		t.Errorf("note = %q", d.note)
	}
}

func TestRepoMapPrefersTheMostSpecificPlace(t *testing.T) {
	m := model{cfg: config.Config{RepoMap: map[string]string{"payments": "billing-svc", "api": "api", "platform": "infra"}}}
	cases := []struct {
		places    []string
		repo, via string
	}{
		{[]string{"Payments", "API", "Platform"}, "billing-svc", "Payments"}, // project beats team
		{[]string{"Search", "API", "Platform"}, "api", "API"},                // team key beats team name
		{[]string{"", "Web", "Platform"}, "infra", "Platform"},
		{[]string{"Web"}, "", ""},
	}
	for _, c := range cases {
		repo, via := m.taskRepo(tracker.Task{Places: c.places})
		if repo != c.repo || via != c.via {
			t.Errorf("places %v: repo %q via %q, want %q via %q", c.places, repo, via, c.repo, c.via)
		}
	}
}

func TestTabSkipsTabsThatAreOff(t *testing.T) {
	m := taskModel(t, config.Config{Linear: true}, tabReview) // no Issues, no ClickUp
	m, _ = press(t, m, "tab")
	if m.tab != tabLinear {
		t.Fatalf("tab from Review went to %d, want Linear", m.tab)
	}
	m, _ = press(t, m, "tab")
	if m.tab != tabMine {
		t.Fatalf("tab from Linear went to %d, want back to Mine", m.tab)
	}
	m, _ = press(t, m, "3")
	if m.tab != tabLinear {
		t.Fatalf("3 went to tab %d, want Linear, the third tab shown", m.tab)
	}
	m, _ = press(t, m, "1", "4")
	if m.tab != tabMine {
		t.Errorf("4 with three tabs moved to tab %d, want no change", m.tab)
	}
}

func TestSubtasksNestUnderTheirParent(t *testing.T) {
	now := time.Now()
	task := func(id, parent, group string, order float64, prio int, age time.Duration) tracker.Task {
		return tracker.Task{Source: tracker.ClickUp, ID: id, Ref: "CU-" + id, Title: id, Parent: parent, Group: group,
			Order: order, Priority: prio, UpdatedAt: now.Add(-age)}
	}
	m := model{grouped: true, collapsed: map[string]bool{}, tab: tabClickUp, cfg: config.Config{ClickUp: true}, tasks: map[tracker.Source][]tracker.Task{
		tracker.ClickUp: {
			task("br2", "br", "Board", 2, 1, time.Minute), // urgent and fresh, but subtasks keep ClickUp's order
			task("br", "", "Board", 0, 3, time.Hour),
			task("br1", "br", "Board", 1, 0, 3*time.Hour),
			task("br1a", "br1", "Board", 0, 0, 3*time.Hour), // a subtask of a subtask
			task("x", "", "Other", 0, 2, 2*time.Hour),
			task("x1", "x", "Board", 0, 0, time.Hour),             // in another list than its parent
			task("lone", "elsewhere", "Board", 0, 0, time.Minute), // its parent is not assigned to you
		},
	}}
	got := func() string {
		var rows []string
		for _, it := range m.items() {
			if it.header {
				rows = append(rows, "["+it.repo+"]")
				continue
			}
			rows = append(rows, fmt.Sprintf("%s:%d:%d", it.task.ID, it.depth, it.subs))
		}
		return strings.Join(rows, " ")
	}
	want := "[Board] br:0:2 br1:1:1 br1a:2:0 br2:1:0 lone:0:0 [Other] x:0:1 x1:1:0"
	if g := got(); g != want {
		t.Errorf("rows\n got %s\nwant %s", g, want)
	}

	// A filter that hides the parent leaves its subtasks at the top level.
	m.filter = "br1"
	if g, want := got(), "[Board] br1:0:1 br1a:1:0"; g != want {
		t.Errorf("filtered rows\n got %s\nwant %s", g, want)
	}
}
