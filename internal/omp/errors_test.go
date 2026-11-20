package omp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

func TestOmpFailures(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "omp", testutil.Rule{Exit: 1})
	if _, err := FetchLimits(); err == nil {
		t.Fatal("limits: expected an error")
	}
	if _, err := FetchStats([]string{"/x"}); err == nil {
		t.Fatal("stats: expected an error")
	}
}

func TestFolderPrefixOfARootOutsideHome(t *testing.T) {
	testutil.Isolate(t)
	if got := sessionFolderPrefix("relative/work"); got != "-relative-work" {
		t.Fatalf("prefix = %q", got)
	}
}

func TestCostMeterErrors(t *testing.T) {
	dir := t.TempDir()
	m := NewCostMeter()

	if _, err := m.SessionCost(filepath.Join(dir, "missing.jsonl")); err == nil {
		t.Fatal("a missing session file is an error")
	}

	asDir := filepath.Join(dir, "odd.jsonl")
	if err := os.Mkdir(asDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SessionCost(asDir); err == nil {
		t.Fatal("a session path that is a folder cannot be read")
	}

	session := filepath.Join(dir, "s.jsonl")
	appendLine(t, session, `{"type":"model_usage","usage":{"cost":{"total":1}}}`+"\n")
	locked := filepath.Join(dir, "s", "locked")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	if _, err := m.SessionCost(session); err == nil {
		t.Fatal("an unreadable subagent folder is an error")
	}
}

func TestCostMeterSkipsBrokenUsageLines(t *testing.T) {
	session := filepath.Join(t.TempDir(), "s.jsonl")
	appendLine(t, session, `{"type":"model_usage","usage": broken`+"\n")
	appendLine(t, session, `{"type":"model_usage","usage":{"cost":{"total":2}}}`+"\n")
	if c, err := NewCostMeter().SessionCost(session); err != nil || c != 2 {
		t.Fatalf("cost %v err %v", c, err)
	}
}
