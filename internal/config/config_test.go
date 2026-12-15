package config

import (
	"strings"
	"testing"
)

func TestTrackersNeedTheirKeys(t *testing.T) {
	cases := []struct {
		trackers, clickup, linear string
		wantErr                   string // "" = loads
		issues, cu, lin           bool
	}{
		{"", "", "", "", true, false, false}, // GitHub issues only, as before
		{"github,clickup", "pk_1", "", "", true, true, false},
		{" Linear ", "", "lin_api_1", "", false, false, true},
		{"clickup", "", "", "CLICKUP_API_TOKEN", false, false, false},
		{"github,linear", "", "", "LINEAR_API_KEY", false, false, false},
		{"github,jira", "", "", `unknown tracker "jira"`, false, false, false},
	}
	for _, c := range cases {
		t.Setenv("CUTIE_DEMO", "")
		t.Setenv("CUTIE_TRACKERS", c.trackers)
		t.Setenv("CLICKUP_API_TOKEN", c.clickup)
		t.Setenv("LINEAR_API_KEY", c.linear)
		cfg, err := Load()
		if c.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("CUTIE_TRACKERS=%q: err = %v, want one naming %s", c.trackers, err, c.wantErr)
			}
			continue
		}
		if err != nil {
			t.Errorf("CUTIE_TRACKERS=%q: %v", c.trackers, err)
			continue
		}
		if cfg.Issues != c.issues || cfg.ClickUp != c.cu || cfg.Linear != c.lin {
			t.Errorf("CUTIE_TRACKERS=%q: issues, clickup, linear = %v %v %v, want %v %v %v", c.trackers, cfg.Issues, cfg.ClickUp, cfg.Linear, c.issues, c.cu, c.lin)
		}
	}
}

func TestDemoShowsEveryTrackerWithoutKeys(t *testing.T) {
	t.Setenv("CUTIE_DEMO", "1")
	t.Setenv("CUTIE_TRACKERS", "")
	t.Setenv("CLICKUP_API_TOKEN", "")
	t.Setenv("LINEAR_API_KEY", "")
	cfg, err := Load()
	if err != nil || !cfg.Issues || !cfg.ClickUp || !cfg.Linear {
		t.Fatalf("demo: err %v, trackers %v %v %v, want all three on", err, cfg.Issues, cfg.ClickUp, cfg.Linear)
	}
}

func TestRepoMap(t *testing.T) {
	t.Setenv("CUTIE_DEMO", "")
	t.Setenv("CUTIE_TRACKERS", "")
	t.Setenv("CUTIE_REPO_MAP", " ENG = api , Billing App=web,")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	// Places match case-insensitively; repo folder names keep their case.
	if len(cfg.RepoMap) != 2 || cfg.RepoMap["eng"] != "api" || cfg.RepoMap["billing app"] != "web" {
		t.Errorf("RepoMap = %v", cfg.RepoMap)
	}
	for _, bad := range []string{"ENG", "ENG=", "=api"} {
		t.Setenv("CUTIE_REPO_MAP", bad)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "CUTIE_REPO_MAP") {
			t.Errorf("CUTIE_REPO_MAP=%q: err = %v, want a CUTIE_REPO_MAP error", bad, err)
		}
	}
}
