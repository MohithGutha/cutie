package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

// clearEnv unsets every CUTIE_* variable for the test, so the developer's own
// settings never leak into it.
func clearEnv(t *testing.T) {
	for _, k := range []string{"CUTIE_ROOT", "CUTIE_AGENT", "CUTIE_INTERVAL", "CUTIE_WATCH_MINUTES", "CUTIE_GUARD", "CUTIE_DEMO", "CUTIE_CONFIG"} {
		t.Setenv(k, "")
	}
}

func TestDefaults(t *testing.T) {
	clearEnv(t)
	home := testutil.Isolate(t)
	testutil.BinDir(t) // no omp on PATH

	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Config{Folders: []Folder{{Path: filepath.Join(home, "Development"), StartIn: StartInClone}}, Interval: 60 * time.Second, Guard: 0.85,
		WatchGap: 30 * time.Minute, AgentKind: "omp", PromptsDir: filepath.Join(state.Dir(), "prompts"), Limits: LimitsOmp, Spend: SpendOmp, MaxAgents: 4, UpdateCheck: true, HasOmp: false, Demo: false, Issues: true, RepoMap: map[string]string{}}
	if !reflect.DeepEqual(c, want) {
		t.Fatalf("got  %+v\nwant %+v", c, want)
	}
}

func TestOmpDetectedOnPath(t *testing.T) {
	clearEnv(t)
	testutil.Isolate(t)
	testutil.NewFake(t, testutil.BinDir(t), "omp")
	if c, _ := Load(); !c.HasOmp {
		t.Fatal("omp on PATH should set HasOmp")
	}
}

func TestEnvOverrides(t *testing.T) {
	clearEnv(t)
	testutil.Isolate(t)
	testutil.BinDir(t)
	t.Setenv("CUTIE_ROOT", "/src")
	t.Setenv("CUTIE_AGENT", "claude")
	t.Setenv("CUTIE_INTERVAL", "15")
	t.Setenv("CUTIE_WATCH_MINUTES", "5")
	t.Setenv("CUTIE_GUARD", "70")

	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Config{Folders: []Folder{{Path: "/src", StartIn: StartInClone}}, Interval: 15 * time.Second, Guard: 0.70, WatchGap: 5 * time.Minute, AgentKind: "claude",
		PromptsDir: filepath.Join(state.Dir(), "prompts"), Limits: LimitsOmp, Spend: SpendOmp, MaxAgents: 4, UpdateCheck: true, Issues: true, RepoMap: map[string]string{}}
	if !reflect.DeepEqual(c, want) {
		t.Fatalf("got  %+v\nwant %+v", c, want)
	}
}

func TestDemoPretendsOmpIsThere(t *testing.T) {
	clearEnv(t)
	testutil.Isolate(t)
	testutil.BinDir(t)
	t.Setenv("CUTIE_DEMO", "1")
	if c, _ := Load(); !c.Demo || !c.HasOmp {
		t.Fatalf("demo: %+v", c)
	}
}

func TestInvalidEnvIsRejected(t *testing.T) {
	cases := map[string][]string{
		"CUTIE_INTERVAL":      {"9", "abc", "-1"},
		"CUTIE_WATCH_MINUTES": {"0", "x"},
		"CUTIE_GUARD":         {"0", "101", "high"},
	}
	for key, values := range cases {
		for _, v := range values {
			clearEnv(t)
			testutil.Isolate(t)
			testutil.BinDir(t)
			t.Setenv(key, v)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), key) {
				t.Errorf("%s=%q: err = %v, want one naming %s", key, v, err, key)
			}
		}
	}
}

func TestNoHomeWithoutRoot(t *testing.T) {
	clearEnv(t)
	testutil.BinDir(t)
	t.Setenv("HOME", "")
	if _, err := Load(); err == nil {
		t.Fatal("without CUTIE_ROOT or HOME there is no default root")
	}
}
