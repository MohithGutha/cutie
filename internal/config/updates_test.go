package config

import (
	"strings"
	"testing"
)

// The upstream release check is on unless the config turns it off.
func TestUpdateCheckIsOnUnlessTurnedOff(t *testing.T) {
	fresh(t)
	if c, err := Load(); err != nil || !c.UpdateCheck {
		t.Fatalf("default: %v %v", c.UpdateCheck, err)
	}
	writeConfig(t, "[updates]\ncheck = false\n")
	if c, err := Load(); err != nil || c.UpdateCheck {
		t.Fatalf("turned off: %v %v", c.UpdateCheck, err)
	}
	writeConfig(t, "[updates]\ncheck = true\n")
	if c, _ := Load(); !c.UpdateCheck {
		t.Fatal("turned on")
	}
	writeConfig(t, "[updates]\ncheck = \"no\"\n")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "check") {
		t.Fatalf("not a boolean: %v", err)
	}
}
