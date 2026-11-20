package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

func TestDirIsUnderTheUserConfigDir(t *testing.T) {
	testutil.Isolate(t)
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if Dir() != filepath.Join(base, "cutie") {
		t.Fatalf("Dir = %q", Dir())
	}
}

func TestWatchesAndSizesRoundTrip(t *testing.T) {
	testutil.Isolate(t)

	w, err := LoadWatches()
	if err != nil || len(w) != 0 {
		t.Fatalf("missing file: %v %v", w, err)
	}
	s, err := LoadSizes()
	if err != nil || s != DefaultSizes() {
		t.Fatalf("missing sizes file should give defaults: %+v %v", s, err)
	}

	w = Watches{"acme/api#1": "2026-11-01T10:00:00Z"}
	if err := w.Save(); err != nil {
		t.Fatal(err)
	}
	s.List = 0.4
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	w2, _ := LoadWatches()
	s2, _ := LoadSizes()
	if w2["acme/api#1"] != w["acme/api#1"] || s2.List != 0.4 || s2.Detail != DefaultSizes().Detail {
		t.Fatalf("round trip: %v %+v", w2, s2)
	}
}

func TestCorruptStateFileNamesThePath(t *testing.T) {
	testutil.Isolate(t)
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(Dir(), "watches.json"), []byte("{nope"), 0o644)
	if _, err := LoadWatches(); err == nil || !strings.Contains(err.Error(), "watches.json") {
		t.Fatalf("err = %v", err)
	}
}
