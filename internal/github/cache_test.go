package github

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeAPI answers the list and detail queries for your open PRs, id → updatedAt minute.
type fakeAPI struct {
	prs     map[string]int
	asked   [][]string // the IDs of each detail query
	failing int        // fail the detail query with this number, from 1
}

func (a *fakeAPI) query(out any, query string, args ...string) error {
	at := func(id string) string { return fmt.Sprintf("2026-12-01T10:%02d:00Z", a.prs[id]) }
	var nodes []string
	if query == listQuery {
		for id := range a.prs {
			nodes = append(nodes, fmt.Sprintf(`{"id":%q,"updatedAt":%q}`, id, at(id)))
		}
		slices.Sort(nodes)
		return json.Unmarshal([]byte(`{"viewer":{"login":"me"},"mine":{"nodes":[`+strings.Join(nodes, ",")+`]}}`), out)
	}
	var ids []string
	for _, arg := range args {
		if id, ok := strings.CutPrefix(arg, "ids[]="); ok {
			ids = append(ids, id)
			nodes = append(nodes, fmt.Sprintf(`{"id":%q,"title":%q,"updatedAt":%q,"author":{"login":"me","__typename":"User"},"repository":{"nameWithOwner":"acme/api","name":"api"}}`, id, "PR "+id, at(id)))
		}
	}
	a.asked = append(a.asked, ids)
	if len(a.asked) == a.failing {
		return errors.New("connection reset")
	}
	return json.Unmarshal([]byte(`{"nodes":[`+strings.Join(nodes, ",")+`]}`), out)
}

func (a *fakeAPI) fetcher(file string) *Fetcher {
	f := NewFetcher(file, "")
	f.query = a.query
	a.asked = nil
	return f
}

func TestNextRunStartsFromTheSavedPRs(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", "prs.json")
	api := &fakeAPI{prs: map[string]int{"a": 1, "b": 1, "c": 1}}
	if s, at := api.fetcher(file).Saved(); len(s.Mine) != 0 || !at.IsZero() {
		t.Fatalf("saved without a file: %v from %v", s, at)
	}
	if _, err := api.fetcher(file).Fetch(); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("private PRs saved as %v, %v", st, err)
	}

	api.prs = map[string]int{"a": 1, "b": 2, "d": 1} // b changed, c closed, d is new
	f := api.fetcher(file)
	if s, at := f.Saved(); len(s.Mine) != 3 || s.Mine[0].Title != "PR a" || s.Login != "me" || time.Since(at) > time.Minute {
		t.Fatalf("saved = %+v from %v", s, at)
	}
	s, err := f.Fetch()
	if err != nil || len(s.Mine) != 3 {
		t.Fatalf("fetched %+v, %v", s, err)
	}
	if len(api.asked) != 1 || !slices.Equal(api.asked[0], []string{"b", "d"}) {
		t.Fatalf("asked for %v, want only what changed", api.asked)
	}
	if _, ok := api.fetcher(file).cache["c"]; ok {
		t.Error("the closed PR is still saved")
	}
}

func TestAgedPRsNeverAddAQuery(t *testing.T) {
	file := filepath.Join(t.TempDir(), "prs.json")
	api := &fakeAPI{prs: map[string]int{}}
	for i := range 45 {
		api.prs[fmt.Sprintf("p%02d", i)] = 1
	}
	f := api.fetcher(file)
	if _, err := f.Fetch(); err != nil {
		t.Fatal(err)
	}
	for id, c := range f.cache { // p00 is the oldest
		var n int
		fmt.Sscanf(id, "p%d", &n)
		c.At = time.Now().Add(-48*time.Hour + time.Duration(n)*time.Minute)
		f.cache[id] = c
	}
	api.prs["new"], api.asked = 1, nil
	if _, err := f.Fetch(); err != nil {
		t.Fatal(err)
	}
	if len(api.asked) != 1 || len(api.asked[0]) != detailBatch || api.asked[0][0] != "new" || api.asked[0][1] != "p00" {
		t.Fatalf("asked for %v, want the new PR, then the oldest, in one batch", api.asked)
	}
}

func TestFailedFetchKeepsWhatArrived(t *testing.T) {
	file := filepath.Join(t.TempDir(), "prs.json")
	api := &fakeAPI{prs: map[string]int{}}
	for i := range 30 {
		api.prs[fmt.Sprintf("p%02d", i)] = 1
	}
	f := api.fetcher(file)
	api.failing = 2
	if _, err := f.Fetch(); err == nil {
		t.Fatal("the second batch should have failed")
	}
	api.failing = 0
	f = api.fetcher(file)
	if _, at := f.Saved(); !at.IsZero() {
		t.Error("half a list was saved as a whole one")
	}
	if _, err := f.Fetch(); err != nil {
		t.Fatal(err)
	}
	if len(api.asked) != 1 || len(api.asked[0]) != 10 {
		t.Fatalf("asked for %v, want the 10 PRs still missing", api.asked)
	}
}

func TestDamagedOrOlderCacheIsIgnored(t *testing.T) {
	for name, content := range map[string]string{
		"damaged":       `{"PRs":`,
		"other queries": `{"Queries":"query { old }","At":"2026-12-01T10:00:00Z","Snapshot":{"Login":"me"},"PRs":{"a":{}}}`,
	} {
		file := filepath.Join(t.TempDir(), "prs.json")
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if s, at := NewFetcher(file, "").Saved(); s.Login != "" || !at.IsZero() {
			t.Errorf("%s: read %+v", name, s)
		}
	}
}

// A saved list fetched under other search filters is not reused: changing
// github.include_owners must not open cutie on PRs from owners it now leaves out.
func TestCacheFromOtherSearchFiltersIsIgnored(t *testing.T) {
	file := filepath.Join(t.TempDir(), "prs.json")
	api := &fakeAPI{prs: map[string]int{"a": 1}}
	f := NewFetcher(file, "user:acme")
	f.query = api.query
	if _, err := f.Fetch(); err != nil {
		t.Fatal(err)
	}
	if s, _ := NewFetcher(file, "user:acme").Saved(); s.Login != "me" {
		t.Fatalf("same filters: saved %+v", s)
	}
	if s, at := NewFetcher(file, "user:other").Saved(); s.Login != "" || !at.IsZero() {
		t.Fatalf("other filters reused the saved list: %+v", s)
	}
}
