package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestFakeAnswersFromFirstMatchingRuleAndLogsArgs(t *testing.T) {
	bin := BinDir(t)
	f := NewFake(t, bin, "tool",
		Rule{Match: "list", Stdout: `{"a":1}`},
		Rule{Match: "boom", Stderr: "bad", Exit: 3},
		Rule{Match: "", Stdout: "fallback"},
	)

	out, err := exec.Command("tool", "list", "x").Output()
	if err != nil || string(out) != `{"a":1}` {
		t.Fatalf("list: out=%q err=%v", out, err)
	}
	cmd := exec.Command("tool", "boom")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err = cmd.Run()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 3 || stderr.String() != "bad" {
		t.Fatalf("boom: err=%v stderr=%q", err, stderr.String())
	}
	if out, _ := exec.Command("tool", "other").Output(); string(out) != "fallback" {
		t.Fatalf("fallback: %q", out)
	}
	if _, err := exec.Command("tool", "multi\nline", "q").Output(); err != nil {
		t.Fatal(err)
	}

	want := [][]string{{"list", "x"}, {"boom"}, {"other"}, {"multi\nline", "q"}}
	if got := f.Calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q, want %q", got, want)
	}
	if got := f.CallsWith("boom"); len(got) != 1 {
		t.Fatalf("CallsWith(boom) = %q", got)
	}
}

func TestFakeWithoutMatchingRuleFails(t *testing.T) {
	bin := BinDir(t)
	NewFake(t, bin, "tool", Rule{Match: "only-this"})
	if err := exec.Command("tool", "else").Run(); err == nil {
		t.Fatal("expected a failure for an unmatched call")
	}
}

// recorder stands in for testing.TB and records Fatal calls instead of stopping.
type recorder struct {
	testing.TB
	fatals int
}

func (r *recorder) Helper()               {}
func (r *recorder) Fatal(...any)          { r.fatals++ }
func (r *recorder) Fatalf(string, ...any) { r.fatals++ }

func TestFakeReportsSetupFailures(t *testing.T) {
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r := &recorder{TB: t}
	f := NewFake(r, notADir, "tool", Rule{Match: "x", Once: true})
	if r.fatals != 7 { // folder, script, the rule's 4 files and its once marker
		t.Fatalf("fatals = %d, want 7", r.fatals)
	}
	f.Calls()
	if r.fatals != 8 { // unreadable log
		t.Fatalf("fatals = %d, want 8", r.fatals)
	}
}

func TestOnceRuleAnswersOnlyTheFirstMatch(t *testing.T) {
	bin := BinDir(t)
	f := NewFake(t, bin, "tool", Rule{Match: "list", Stdout: "first", Once: true}, Rule{Match: "list", Stdout: "later"})
	for _, want := range []string{"first", "later", "later"} {
		if out, _ := exec.Command(filepath.Join(bin, "tool"), "list").Output(); string(out) != want {
			t.Fatalf("got %q, want %q", out, want)
		}
	}
	f.SetRules(Rule{Match: "list", Stdout: "again", Once: true})
	if out, _ := exec.Command(filepath.Join(bin, "tool"), "list").Output(); string(out) != "again" {
		t.Fatalf("new rules start unused: %q", out)
	}
}

func TestCallsBeforeAndWithoutArguments(t *testing.T) {
	bin := BinDir(t)
	f := NewFake(t, bin, "tool", Rule{})
	if f.Calls() != nil {
		t.Fatal("no calls yet")
	}
	if err := os.WriteFile(filepath.Join(bin, ".fake-tool", "log"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if f.Calls() != nil {
		t.Fatal("an empty log has no calls")
	}
	if err := exec.Command("tool").Run(); err != nil {
		t.Fatal(err)
	}
	if c := f.Calls(); len(c) != 1 || c[0] != nil {
		t.Fatalf("a call without arguments = %q", c)
	}
}
