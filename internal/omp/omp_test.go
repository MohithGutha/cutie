package omp

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
	"github.com/rohansharmasitoula/cutie/internal/usage"
)

const usageJSON = `Fetching…
{"reports":[{"provider":"anthropic","limits":[
 {"id":"anthropic:5h","window":{"id":"5h","resetsAt":1798000000000},"amount":{"usedFraction":0.22}},
 {"id":"anthropic:7d","window":{"id":"7d","resetsAt":1798500000000},"amount":{"usedFraction":0.63}},
 {"id":"anthropic:7d:fable","window":{"id":"7d","resetsAt":1798500000000},"amount":{"usedFraction":0}}]}]}`

func TestFetchLimits(t *testing.T) {
	omp := testutil.NewFake(t, testutil.BinDir(t), "omp", testutil.Rule{Match: "usage", Stdout: usageJSON})
	limits, err := FetchLimits()
	if err != nil {
		t.Fatal(err)
	}
	if len(limits) != 2 {
		t.Fatalf("per-model windows must be skipped, got %+v", limits)
	}
	if limits[0].Window != "5h" || limits[0].Used != 0.22 || !limits[0].ResetsAt.Equal(time.UnixMilli(1798000000000)) {
		t.Fatalf("5h = %+v", limits[0])
	}
	if limits[1].Window != "7d" || limits[1].Used != 0.63 {
		t.Fatalf("7d = %+v", limits[1])
	}
	if c := omp.Calls(); len(c) != 1 || len(c[0]) != 4 || c[0][0] != "usage" || c[0][1] != "--json" || c[0][2] != "-p" || c[0][3] != "anthropic" {
		t.Fatalf("omp called as %q", c)
	}
}

func TestFetchStats(t *testing.T) {
	home := testutil.Isolate(t)
	root := filepath.Join(home, "Development")
	testutil.NewFake(t, testutil.BinDir(t), "omp", testutil.Rule{Match: "stats", Stdout: `Syncing session files...
{"overall":{"totalCost":48.2},
 "timeSeries":[{"timestamp":3000,"tokens":30,"cost":1},{"timestamp":1000,"tokens":10,"cost":1},{"timestamp":2000,"tokens":20,"cost":1}],
 "byModel":[{"model":"claude-sonnet-4","totalCost":2},{"model":"claude-opus-4","totalCost":40},{"model":"gpt-x","totalCost":6.2}],
 "byFolder":[{"folder":"-Development-web","totalCost":10},{"folder":"-Development","totalCost":5},{"folder":"-Development-api","totalCost":30},{"folder":"-elsewhere-x","totalCost":3.2}]}`})

	s, err := FetchStats([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	if s.Cost != 48.2 || s.Tokens != 60 {
		t.Fatalf("cost %v tokens %v", s.Cost, s.Tokens)
	}
	if len(s.HourlyTokens) != 3 || s.HourlyTokens[0] != 10 || s.HourlyTokens[2] != 30 {
		t.Fatalf("hourly tokens must be oldest first: %v", s.HourlyTokens)
	}
	if s.Models[0] != (usage.Share{Name: "opus-4", Cost: 40}) || s.Models[1] != (usage.Share{Name: "gpt-x", Cost: 6.2}) || s.Models[2] != (usage.Share{Name: "sonnet-4", Cost: 2}) {
		t.Fatalf("models (by cost, claude- trimmed): %+v", s.Models)
	}
	want := []usage.Share{{Name: "api", Cost: 30}, {Name: "web", Cost: 10}, {Name: "Development", Cost: 5}, {Name: "elsewhere-x", Cost: 3.2}}
	for i, w := range want {
		if s.Folders[i] != w {
			t.Fatalf("folders = %+v, want %+v", s.Folders, want)
		}
	}
}

func appendLine(t *testing.T, path, line string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(line); err != nil {
		t.Fatal(err)
	}
}

func TestCostMeterSumsSessionAndSubagentsIncrementally(t *testing.T) {
	dir := t.TempDir()
	session := filepath.Join(dir, "s.jsonl")
	appendLine(t, session, `{"type":"message","message":{"role":"assistant","usage":{"cost":{"total":1.5}}}}`+"\n")
	appendLine(t, session, `{"type":"message","message":{"role":"user","usage":{"cost":{"total":99}}}}`+"\n")
	appendLine(t, session, `{"type":"model_usage","usage":{"cost":{"total":0.25}}}`+"\n")
	appendLine(t, session, `{"type":"note","text":"no usage here"}`+"\n")
	if err := os.MkdirAll(filepath.Join(dir, "s", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	appendLine(t, filepath.Join(dir, "s", "sub", "a.jsonl"), `{"type":"model_usage","usage":{"cost":{"total":2}}}`+"\n")

	m := NewCostMeter()
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-9 }
	if c, err := m.SessionCost(session); err != nil || !near(c, 3.75) {
		t.Fatalf("cost = %v err %v, want 3.75", c, err)
	}
	// A half-written line is not counted until it is complete.
	appendLine(t, session, `{"type":"model_usage","usage":{"cost":{"total":1}}`)
	if c, _ := m.SessionCost(session); !near(c, 3.75) {
		t.Fatalf("partial line counted: %v", c)
	}
	appendLine(t, session, "}\n")
	if c, _ := m.SessionCost(session); !near(c, 4.75) {
		t.Fatalf("after completing the line: %v, want 4.75", c)
	}
	// Already-read lines are not counted twice.
	if c, _ := m.SessionCost(session); !near(c, 4.75) {
		t.Fatalf("re-read counted twice: %v", c)
	}
}

func TestCostMeterWithoutSubagentFolder(t *testing.T) {
	session := filepath.Join(t.TempDir(), "solo.jsonl")
	appendLine(t, session, `{"type":"model_usage","usage":{"cost":{"total":0.5}}}`+"\n")
	if c, err := NewCostMeter().SessionCost(session); err != nil || c != 0.5 {
		t.Fatalf("cost %v err %v", c, err)
	}
}

func TestFolderNamesUseTheClosestRoot(t *testing.T) {
	home := testutil.Isolate(t)
	roots := []string{filepath.Join(home, "code"), filepath.Join(home, "code", "work"), filepath.Join(home, "notes")}
	cases := map[string]string{
		"-code-tool":     "tool", // under ~/code
		"-code-work-api": "api",  // the longer root ~/code/work wins
		"-code-work":     "work", // a root itself is named by its last element
		"-code":          "code",
		"-codex-x":       "codex-x", // a name that merely starts like a root is not under it
		"-elsewhere":     "elsewhere",
	}
	for folder, want := range cases {
		if got := folderName(folder, roots); got != want {
			t.Errorf("folderName(%q) = %q, want %q", folder, got, want)
		}
	}
	reversed := []string{roots[2], roots[1], roots[0]} // the order of the folders does not matter
	if got := folderName("-code-work-api", reversed); got != "api" {
		t.Errorf("longest root, any order: %q", got)
	}
}

func TestGPTAccounts(t *testing.T) {
	now := time.UnixMilli(1_000_000)
	var reports []report
	if err := json.Unmarshal([]byte(`[{"fetchedAt":900000,"metadata":{"email":"a@b.c","planType":"team"},"limits":[
		{"id":"openai-codex:primary","scope":{"shared":true},"window":{"id":"5h","resetsAt":2000000},"amount":{"usedFraction":0.4}},
		{"id":"openai-codex:secondary","scope":{"shared":true},"window":{"id":"7d","resetsAt":999999},"amount":{"usedFraction":0.9}},
		{"id":"no-reset","scope":{"shared":true},"window":{"id":"30d"},"amount":{"usedFraction":0.7}},
		{"id":"one-model","scope":{},"window":{"id":"5h","resetsAt":2000000},"amount":{"usedFraction":1}},
		{"id":"unreported","scope":{"shared":true},"window":{"id":"1d","resetsAt":2000000},"amount":{}}]}]`), &reports); err != nil {
		t.Fatal(err)
	}
	got := gptAccounts(reports, now)
	if len(got) != 1 || got[0].Email != "a@b.c" || got[0].Plan != "team" || got[0].FetchedAt.UnixMilli() != 900000 {
		t.Fatalf("accounts = %+v", got)
	}
	want := []Limit{
		{"5h", 0.4, time.UnixMilli(2_000_000)},
		{"7d", 0, time.UnixMilli(999_999)}, // its reset passed since the report: started over
		{"30d", 0.7, time.Time{}},          // no reset time is not a passed one
	}
	if len(got[0].Limits) != len(want) {
		t.Fatalf("limits = %+v, want %+v", got[0].Limits, want)
	}
	for i, w := range want {
		if got[0].Limits[i] != w {
			t.Errorf("limit %d = %+v, want %+v", i, got[0].Limits[i], w)
		}
	}
}
