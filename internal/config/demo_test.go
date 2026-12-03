package config

import (
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

// CUTIE_DEMO=herdr opens real panes, so it refuses to run outside a herdr pane.
func TestDemoWithHerdr(t *testing.T) {
	clearEnv(t)
	testutil.Isolate(t)
	testutil.BinDir(t)
	t.Setenv("CUTIE_DEMO", "herdr")
	t.Setenv("HERDR_PANE_ID", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "herdr --session cutie-demo") {
		t.Fatalf("outside herdr: %v", err)
	}
	t.Setenv("HERDR_PANE_ID", "p1")
	c, err := Load()
	if err != nil || !c.Demo || !c.DemoHerdr || !c.HasOmp {
		t.Fatalf("inside herdr: %+v %v", c, err)
	}
	t.Setenv("CUTIE_DEMO", "1")
	if c, _ := Load(); c.DemoHerdr {
		t.Fatal("CUTIE_DEMO=1 keeps herdr out")
	}
}
