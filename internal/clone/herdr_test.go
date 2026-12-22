package clone

import (
	"context"
	"strings"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

// The clone agent starts with the kind and arguments of the folder it clones into.
func TestHerdrRunnerStartsTheFoldersAgent(t *testing.T) {
	herdr := testutil.NewFake(t, testutil.BinDir(t), "herdr",
		testutil.Rule{Match: "workspace list", Stdout: `{"result":{"workspaces":[]}}`},
		testutil.Rule{Match: "workspace create", Stdout: `{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t"},"root_pane":{"pane_id":"p9"}}}`},
		testutil.Rule{Stdout: `{"result":{}}`},
	)
	pane, err := HerdrRunner{Kind: "codex", Args: []string{"--model", "x y"}}.StartAgent(context.Background(), "cln-api", t.TempDir(), "clone it")
	if err != nil || pane != "p9" {
		t.Fatalf("pane %q, err %v", pane, err)
	}
	c := herdr.CallsWith("agent start")
	if len(c) != 1 || !strings.HasSuffix(strings.Join(c[0], "|"), "cln-api|--kind|codex|--pane|p9|--timeout|60000|--|--model|x y") {
		t.Fatalf("start = %q", c)
	}
}
