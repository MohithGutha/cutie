package omp

import (
	"encoding/json"
	"testing"
	"time"
)

func TestGPTAccounts(t *testing.T) {
	now := time.UnixMilli(1_000_000)
	var reports []report
	if err := json.Unmarshal([]byte(`[{"fetchedAt":900000,"metadata":{"email":"a@b.c","planType":"team"},"limits":[
		{"id":"openai-codex:primary","scope":{"shared":true},"window":{"id":"5h","resetsAt":2000000},"amount":{"usedFraction":0.4}},
		{"id":"openai-codex:secondary","scope":{"shared":true},"window":{"id":"7d","resetsAt":999999},"amount":{"usedFraction":0.9}},
		{"id":"no-reset","scope":{"shared":true},"window":{"id":"30d"},"amount":{"usedFraction":0.7}},
		{"id":"one-model","scope":{},"window":{"id":"5h","resetsAt":2000000},"amount":{"usedFraction":1}},
		{"id":"unreported","scope":{"shared":true},"window":{"id":"1d","resetsAt":2000000},"amount":{}}]}]`), &reports); err != nil {
		t.Fatal(err)
	}
	got := gptAccounts(reports, now)
	if len(got) != 1 || got[0].Email != "a@b.c" || got[0].Plan != "team" || got[0].FetchedAt.UnixMilli() != 900000 {
		t.Fatalf("accounts = %+v", got)
	}
	want := []Limit{
		{"5h", 0.4, time.UnixMilli(2_000_000)},
		{"7d", 0, time.UnixMilli(999_999)}, // its reset passed since the report: started over
		{"30d", 0.7, time.Time{}},          // no reset time is not a passed one
	}
	if len(got[0].Limits) != len(want) {
		t.Fatalf("limits = %+v, want %+v", got[0].Limits, want)
	}
	for i, w := range want {
		if got[0].Limits[i] != w {
			t.Errorf("limit %d = %+v, want %+v", i, got[0].Limits[i], w)
		}
	}
}
