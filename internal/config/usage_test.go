package config

import (
	"strings"
	"testing"
)

func TestUsageAndAgentCap(t *testing.T) {
	fresh(t)
	writeConfig(t, "[usage]\nlimits = \"none\"\nspend = \"claude-code\"\n[agents]\nmax_running = 2\n")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Limits != LimitsNone || c.Spend != SpendClaudeCode || c.MaxAgents != 2 {
		t.Fatalf("%+v", c)
	}
	writeConfig(t, "[agents]\nmax_running = 0\n[usage]\nspend = \"none\"\nlimits = \"omp\"\n")
	if c, _ = Load(); c.MaxAgents != 0 || c.Spend != SpendNone || c.Limits != LimitsOmp {
		t.Fatalf("0 turns the cap off: %+v", c)
	}
	writeConfig(t, "[usage]\nspend = \"omp\"\n")
	if c, _ = Load(); c.Spend != SpendOmp || c.MaxAgents != 4 || c.Limits != LimitsOmp {
		t.Fatalf("defaults: %+v", c)
	}
}

func TestUsageAndAgentCapErrors(t *testing.T) {
	cases := map[string]string{
		"[usage]\nlimits = \"claude-code\"\n": `usage.limits must be "omp" or "none", got "claude-code"`,
		"[usage]\nspend = \"anthropic\"\n":    `usage.spend must be "omp", "claude-code" or "none", got "anthropic"`,
		"[agents]\nmax_running = -1\n":        "agents.max_running must be 0 (no cap) or more, got -1",
	}
	for body, want := range cases {
		fresh(t)
		path := writeConfig(t, body)
		if _, err := Load(); err == nil || !strings.HasPrefix(err.Error(), path+": ") || !strings.Contains(err.Error(), want) {
			t.Errorf("%q:\n got  %v\n want …%s…", body, err, want)
		}
	}
}
