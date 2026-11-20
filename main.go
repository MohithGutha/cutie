// Command cutie is a terminal dashboard for your GitHub pull requests and the coding
// agents working on them in herdr.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/rohansharmasitoula/cutie/internal/agents"
	"github.com/rohansharmasitoula/cutie/internal/config"
	"github.com/rohansharmasitoula/cutie/internal/state"
	"github.com/rohansharmasitoula/cutie/internal/ui"
	"github.com/rohansharmasitoula/cutie/internal/utils"
)

// exit and runUI are os.Exit and ui.Run; tests swap them so main runs in-process.
var (
	exit  = os.Exit
	runUI = ui.Run
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "cutie:", err)
		exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	prompts, err := agents.LoadPrompts(filepath.Join(state.Dir(), "prompts"))
	if err != nil {
		return utils.Wrap("loading prompts", err)
	}
	watches, err := state.LoadWatches()
	if err != nil {
		return utils.Wrap("loading watches", err)
	}
	sizes, err := state.LoadSizes()
	if err != nil {
		return utils.Wrap("loading sizes", err)
	}
	return runUI(cfg, prompts, watches, sizes)
}
