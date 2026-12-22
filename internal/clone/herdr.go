package clone

import (
	"context"

	"github.com/rohansharmasitoula/cutie/internal/herdr"
)

// HerdrRunner runs the cloning agent in a herdr pane of the "cutie-clone" workspace.
// Kind and Args are the herdr agent kind and its extra arguments (see config.AgentFor).
//
// herdr.StartAgent blocks until the agent is ready and has the prompt (up to ten
// minutes if the agent stops at a startup question) and cannot be cancelled, so ctx is
// only checked before it starts.
type HerdrRunner struct {
	Kind string
	Args []string
}

func (r HerdrRunner) StartAgent(ctx context.Context, name, dir, prompt string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	pane, err := herdr.FreePane("cutie-clone", "clone "+name, dir)
	if err != nil {
		return "", err
	}
	return pane, herdr.StartAgent(name, r.Kind, pane, prompt, r.Args)
}

func (HerdrRunner) AgentStatus(name string) (string, bool, error) {
	list, err := herdr.ListAgents()
	if err != nil {
		return "", false, err
	}
	for _, a := range list {
		if a.Name == name {
			return a.Status, true, nil
		}
	}
	return "", false, nil
}

func (HerdrRunner) Close(pane string) error { return herdr.ClosePane(pane) }
