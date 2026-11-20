package state

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

func TestDirWithoutAHomeFallsBackToDotConfig(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	if got := Dir(); got != filepath.Join(".config", "cutie") {
		t.Fatalf("Dir = %q", got)
	}
}

func TestUnreadableStateFile(t *testing.T) {
	testutil.Isolate(t)
	if err := os.MkdirAll(filepath.Join(Dir(), "watches.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWatches(); err == nil {
		t.Fatal("a state path that is a folder cannot be read")
	}
}

func TestSaveFailures(t *testing.T) {
	testutil.Isolate(t)
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(base, nil, 0o644); err != nil { // the config folder is a file
		t.Fatal(err)
	}
	if err := (Watches{}).Save(); err == nil {
		t.Fatal("saving under a file should fail")
	}

	testutil.Isolate(t)
	if err := saveState("x.json", make(chan int)); err == nil {
		t.Fatal("a value JSON cannot encode should fail")
	}
}
