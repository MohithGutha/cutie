package config

import (
	"strings"
	"testing"
)

// Autopilot posts reviews without asking, so it is off unless the config turns it on.
func TestAutopilotIsOffUnlessTurnedOn(t *testing.T) {
	fresh(t)
	if c, err := Load(); err != nil || c.Autopilot {
		t.Fatalf("default: %v %v", c.Autopilot, err)
	}
	writeConfig(t, "[reviews]\nautopilot = true\n")
	if c, err := Load(); err != nil || !c.Autopilot {
		t.Fatalf("turned on: %v %v", c.Autopilot, err)
	}
	writeConfig(t, "[reviews]\nautopilot = false\n")
	if c, _ := Load(); c.Autopilot {
		t.Fatal("turned off")
	}
	writeConfig(t, "[reviews]\nautopilot = \"yes\"\n")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "autopilot") {
		t.Fatalf("not a boolean: %v", err)
	}
}

// The demos post nothing, so they show autopilot whatever the config says.
func TestDemosAllowAutopilot(t *testing.T) {
	fresh(t)
	writeConfig(t, "[reviews]\nautopilot = false\n")
	t.Setenv("CUTIE_DEMO", "1")
	if c, _ := Load(); !c.Autopilot {
		t.Fatal("CUTIE_DEMO=1")
	}
	t.Setenv("CUTIE_DEMO", "herdr")
	t.Setenv("HERDR_PANE_ID", "p1")
	if c, _ := Load(); !c.Autopilot {
		t.Fatal("CUTIE_DEMO=herdr")
	}
}

// reviews.priority names the people whose PRs you review go first; none by default.
func TestAutoQueue(t *testing.T) {
	fresh(t)
	if c, err := Load(); err != nil || c.AutoQueue {
		t.Fatalf("off by default: %v %v", c.AutoQueue, err)
	}
	writeConfig(t, "[reviews]\nauto_queue = true\n")
	if c, err := Load(); err != nil || !c.AutoQueue {
		t.Fatalf("on: %v %v", c.AutoQueue, err)
	}
	writeConfig(t, "[reviews]\nauto_queue = \"yes\"\n")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "auto_queue") {
		t.Fatalf("not a bool: %v", err)
	}
}

func TestPriorityPeople(t *testing.T) {
	fresh(t)
	if c, err := Load(); err != nil || len(c.Priority) != 0 {
		t.Fatalf("default: %v %v", c.Priority, err)
	}
	writeConfig(t, "[reviews]\npriority = [\"alice\", \"Bob-2\"]\n")
	if c, err := Load(); err != nil || strings.Join(c.Priority, ",") != "alice,Bob-2" {
		t.Fatalf("listed: %v %v", c.Priority, err)
	}
	writeConfig(t, "[reviews]\npriority = [\"@alice\"]\n")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), `reviews.priority entries must be GitHub user names, got "@alice"`) {
		t.Fatalf("not a user name: %v", err)
	}
	writeConfig(t, "[reviews]\npriority = \"alice\"\n")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "priority") {
		t.Fatalf("not a list: %v", err)
	}
}
