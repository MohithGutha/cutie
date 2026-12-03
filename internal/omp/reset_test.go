package omp

import (
	"fmt"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

// omp keeps each account's last report; a window whose reset has passed since then has
// started over, so it counts as unused.
func TestFetchLimitsZeroesWindowsThatHaveReset(t *testing.T) {
	past, future := time.Now().Add(-time.Hour).UnixMilli(), time.Now().Add(time.Hour).UnixMilli()
	testutil.NewFake(t, testutil.BinDir(t), "omp", testutil.Rule{Match: "usage", Stdout: fmt.Sprintf(`{"reports":[
 {"provider":"anthropic","limits":[{"id":"anthropic:5h","window":{"id":"5h","resetsAt":%d},"amount":{"usedFraction":0.9}}]},
 {"provider":"anthropic","limits":[{"id":"anthropic:5h","window":{"id":"5h","resetsAt":%d},"amount":{"usedFraction":0.4}}]}]}`, past, future)})
	l, err := FetchLimits()
	if err != nil || len(l) != 2 {
		t.Fatalf("one window per account: %+v %v", l, err)
	}
	if l[0].Used != 0 || l[1].Used != 0.4 {
		t.Fatalf("reset window unused, live one kept: %v %v", l[0].Used, l[1].Used)
	}
}
