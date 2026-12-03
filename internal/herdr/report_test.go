package herdr

import (
	"reflect"
	"testing"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

// The calls a scripted demo agent makes to look like a real agent in herdr.
func TestPaneRunReportAndRename(t *testing.T) {
	h := testutil.NewFake(t, testutil.BinDir(t), "herdr", testutil.Rule{Stdout: `{"result":{}}`})
	for _, err := range []error{
		RunInPane("p1", "clear; echo hi"),
		ReportAgent("p1", "omp", "blocked", "waiting for your OK"),
		RenameAgent("p1", "rev-acme-api-9"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	want := [][]string{
		{"pane", "run", "p1", "clear; echo hi"},
		{"pane", "report-agent", "p1", "--source", "cutie", "--agent", "omp", "--state", "blocked", "--message", "waiting for your OK"},
		{"agent", "rename", "p1", "rev-acme-api-9"},
	}
	if got := h.Calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q", got)
	}
}
