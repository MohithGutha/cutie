package agents

import (
	"regexp"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/tracker"
)

// herdr refuses agent names outside this pattern, so a bad name means no agent.
var herdrName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

func TestTaskNameIsAValidHerdrName(t *testing.T) {
	cases := []struct {
		src       tracker.Source
		ref, want string
	}{
		{tracker.ClickUp, "CU-86abc12", "cu-86abc12"},
		{tracker.ClickUp, "DEV-42", "cu-dev-42"}, // a custom task ID
		{tracker.Linear, "ENG-123", "lin-eng-123"},
		{tracker.ClickUp, "Ops Team_Board-1234567890123456789", "cu-ops-team-board-12345678901234"},
		{tracker.ClickUp, "LONG-NAME-OF-A-PROJECT-123456789-", "cu-long-name-of-a-project-123456"},
	}
	for _, c := range cases {
		got := TaskName(tracker.Task{Source: c.src, Ref: c.ref})
		if got != c.want {
			t.Errorf("TaskName(%s %q) = %q, want %q", c.src, c.ref, got, c.want)
		}
		if !herdrName.MatchString(got) || got[len(got)-1] == '-' {
			t.Errorf("TaskName(%s %q) = %q: not a valid herdr name", c.src, c.ref, got)
		}
	}
}
