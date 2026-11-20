package utils

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

func TestRunKeepsStdoutAndNamesTheCommandOnFailure(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "tool",
		testutil.Rule{Match: "loud", Stdout: "partial", Stderr: "  went wrong \n", Exit: 2},
		testutil.Rule{Match: "quiet", Exit: 3},
	)

	out, err := Run("tool", "loud", "x")
	if string(out) != "partial" {
		t.Fatalf("stdout should be kept on failure, got %q", out)
	}
	ce, ok := AsCmdError(err)
	if !ok || ce.Error() != "tool loud: went wrong" {
		t.Fatalf("err = %v", err)
	}
	var exitErr interface{ ExitCode() int }
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
		t.Fatal("CmdError should unwrap to the process error")
	}

	_, err = Run("tool", "quiet")
	if err == nil || !strings.HasPrefix(err.Error(), "tool quiet: exit status 3") {
		t.Fatalf("without stderr the process error is used: %v", err)
	}

	if _, err := Run("missing-tool"); err == nil || !strings.HasPrefix(err.Error(), "missing-tool: ") {
		t.Fatalf("a command with no arguments is labelled by name alone: %v", err)
	}
}

func TestRunJSON(t *testing.T) {
	testutil.NewFake(t, testutil.BinDir(t), "tool",
		testutil.Rule{Match: "good", Stdout: "Syncing…\n{\"n\": 3}"},
		testutil.Rule{Match: "bad", Stdout: "{not json"},
		testutil.Rule{Match: "fail", Exit: 1},
	)
	var v struct{ N int }
	if err := RunJSON(&v, "tool", "good"); err != nil || v.N != 3 {
		t.Fatalf("leading noise should be skipped: %+v %v", v, err)
	}
	if err := RunJSON(&v, "tool", "bad"); err == nil || !strings.HasPrefix(err.Error(), "tool bad: decoding: ") {
		t.Fatalf("decode error: %v", err)
	}
	if err := RunJSON(&v, "tool", "fail"); err == nil {
		t.Fatal("a failing command should fail RunJSON")
	}
}

func TestAsCmdErrorAndWrap(t *testing.T) {
	if _, ok := AsCmdError(errors.New("plain")); ok {
		t.Fatal("a plain error is not a CmdError")
	}
	if Wrap("x", nil) != nil {
		t.Fatal("Wrap keeps nil")
	}
	base := errors.New("boom")
	if err := Wrap("loading", base); err.Error() != "loading: boom" || !errors.Is(err, base) {
		t.Fatalf("Wrap = %v", err)
	}
}

func TestUntil(t *testing.T) {
	if Until(time.Now().Add(-time.Minute)) != "now" {
		t.Fatal("past times are now")
	}
	if got := Until(time.Now().Add(65*time.Minute + 30*time.Second)); got != "1h05" {
		t.Fatalf("Until(1h05) = %q", got)
	}
	if got := Until(time.Now().Add(76*time.Hour + 30*time.Minute)); got != "3d4h" {
		t.Fatalf("Until(3d4h) = %q", got)
	}
}

func TestFitAndSpread(t *testing.T) {
	if Fit("abc", 0) != "" || Fit("abc", -1) != "" {
		t.Fatal("no width, no text")
	}
	if got := Fit("abcdef", 4); got != "abc…" {
		t.Fatalf("Fit truncates: %q", got)
	}
	if got := Fit("ab", 4); got != "ab  " {
		t.Fatalf("Fit pads: %q", got)
	}
	if got := Spread("left", "right", 12); got != "left   right" {
		t.Fatalf("Spread = %q", got)
	}
	if got := Spread("left", "toolongright", 6); got != "toolo…" {
		t.Fatalf("a right side wider than the line takes it all: %q", got)
	}
}
