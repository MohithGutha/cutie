package claudecode

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rohansharmasitoula/cutie/internal/testutil"
)

var now = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

// response is one log line of an assistant response that used in+out+cw+cr tokens.
func response(id, req, model, cwd string, at time.Time, in, out, cw, cr int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":%q,"cwd":%q,"sessionId":"s","message":{"id":%q,"model":%q,"role":"assistant","content":[{"type":"text","text":"mentions \"usage\" too"}],"usage":{"input_tokens":%d,"output_tokens":%d,"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d,"service_tier":"standard"}}}`+"\n",
		at.Format(time.RFC3339Nano), req, cwd, id, model, in, out, cw, cr)
}

func write(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, l := range lines {
		if _, err := f.WriteString(l); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDir(t *testing.T) {
	home := testutil.Isolate(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	if d, err := Dir(); err != nil || d != filepath.Join(home, ".claude", "projects") {
		t.Fatalf("default: %q %v", d, err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "/alt")
	if d, _ := Dir(); d != "/alt/projects" {
		t.Fatalf("CLAUDE_CONFIG_DIR: %q", d)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("HOME", "")
	if _, err := Dir(); err == nil {
		t.Fatal("no home, no default folder")
	}
}

func TestStatsOverTheLast24Hours(t *testing.T) {
	dir := t.TempDir()
	work, notes := "/src/work", "/src/notes"
	a := filepath.Join(dir, "-src-work", "s1.jsonl")
	write(t, a,
		`{"type":"user","message":{"role":"user","content":"no usage key here"}}`+"\n",
		response("m1", "r1", "claude-opus-5", work+"/api", now.Add(-90*time.Minute), 10, 20, 30, 940), // 1000
		response("m1", "r1", "claude-opus-5", work+"/api", now.Add(-90*time.Minute), 10, 20, 30, 940), // the same response streamed again
		response("m2", "r2", "claude-sonnet-5", work, now.Add(-30*time.Minute), 100, 100, 100, 200),   // 500
		response("m0", "r0", "claude-opus-5", work+"/api", now.Add(-25*time.Hour), 9, 9, 9, 9),        // too old
		fmt.Sprintf(`{"type":"user","timestamp":%q,"requestId":"ru","message":{"id":"mu","role":"user","usage":{"input_tokens":5}}}`+"\n", now.Add(-time.Hour).Format(time.RFC3339)),
		`{"type":"assistant","usage": broken json`+"\n",
		`{"type":"assistant","message":{"role":"assistant","content":"usage missing"}}`+"\n",
	)
	write(t, filepath.Join(dir, "-src-work", "s1", "subagents", "agent-x.jsonl"),
		response("m3", "r3", "claude-haiku-5", work+"/web", now.Add(-23*time.Hour-30*time.Minute), 1, 1, 1, 197)) // 200
	write(t, filepath.Join(dir, "-src-notes", "s2.jsonl"),
		response("m4", "r4", "claude-opus-5", notes, now.Add(-10*time.Minute), 0, 300, 0, 0),          // 300
		response("m5", "r5", "claude-opus-5", "/tmp/elsewhere", now.Add(-5*time.Minute), 0, 50, 0, 0)) // 50
	old := filepath.Join(dir, "-src-old", "s3.jsonl")
	write(t, old, response("m6", "r6", "claude-opus-5", work, now.Add(-1*time.Hour), 7, 7, 7, 7))
	if err := os.Chtimes(old, now.Add(-48*time.Hour), now.Add(-48*time.Hour)); err != nil {
		t.Fatal(err)
	}

	r := NewReader(dir, []string{"/src", work})
	s, err := r.Stats(now)
	if err != nil {
		t.Fatal(err)
	}
	if s.Priced() || s.Cost != -1 || s.Tokens != 2050 {
		t.Fatalf("total %d cost %v (a log untouched for a day is not read)", s.Tokens, s.Cost)
	}
	if len(s.HourlyTokens) != 24 || s.HourlyTokens[0] != 200 || s.HourlyTokens[22] != 1000 || s.HourlyTokens[23] != 850 {
		t.Fatalf("hourly = %v", s.HourlyTokens)
	}
	got := fmt.Sprint(s.Models)
	if got != "[{opus-5 -1 1350} {sonnet-5 -1 500} {haiku-5 -1 200}]" {
		t.Fatalf("models = %s", got)
	}
	if got := fmt.Sprint(s.Folders); got != "[{api -1 1000} {work -1 500} {notes -1 300} {web -1 200} {elsewhere -1 50}]" {
		t.Fatalf("folders = %s", got)
	}

	// New lines are read on; a half-written one waits until it is complete.
	line := response("m7", "r7", "claude-opus-5", work, now.Add(-time.Minute), 0, 0, 0, 1000)
	write(t, a, line[:40])
	if s, _ = r.Stats(now); s.Tokens != 2050 {
		t.Fatalf("a partial line was counted: %d", s.Tokens)
	}
	write(t, a, line[40:])
	if s, _ = r.Stats(now); s.Tokens != 3050 {
		t.Fatalf("after the line completes: %d", s.Tokens)
	}
	// A day later the window has moved past everything.
	if s, _ = r.Stats(now.Add(25 * time.Hour)); s.Tokens != 0 || len(s.Models) != 0 {
		t.Fatalf("old responses leave the window: %+v", s)
	}
}

func TestSessionTokens(t *testing.T) {
	dir := t.TempDir()
	id := "4dc80e45-af15-46f4-a24a-bf0000000000"
	write(t, filepath.Join(dir, "-p", id+".jsonl"),
		response("a", "1", "claude-opus-5", "/p", now.Add(-48*time.Hour), 0, 0, 0, 100), // older than a day still counts
		response("b", "2", "claude-opus-5", "/p", now, 0, 0, 0, 20))
	write(t, filepath.Join(dir, "-p", id, "subagents", "agent-1.jsonl"), response("c", "3", "claude-haiku-5", "/p", now, 0, 0, 0, 3))
	write(t, filepath.Join(dir, "-p", id, "subagents", "agent-1.meta.json"), `{"usage":1}`)
	write(t, filepath.Join(dir, "-q", "other.jsonl"), response("d", "4", "claude-opus-5", "/q", now, 0, 0, 0, 999))
	if err := os.WriteFile(filepath.Join(dir, "stray-file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	r := NewReader(dir, nil)
	if n, err := r.SessionTokens(id); err != nil || n != 123 {
		t.Fatalf("tokens %d err %v, want 123 (session + subagent)", n, err)
	}
	write(t, filepath.Join(dir, "-p", id+".jsonl"), response("e", "5", "claude-opus-5", "/p", now, 0, 0, 0, 7))
	if n, _ := r.SessionTokens(id); n != 130 {
		t.Fatalf("read on: %d", n)
	}
	if _, err := r.SessionTokens("nope-0000"); err == nil || !strings.Contains(err.Error(), "no log for") {
		t.Fatalf("unknown session: %v", err)
	}
	if _, err := r.SessionTokens("../etc/passwd"); err == nil || !strings.Contains(err.Error(), "not a Claude Code session id") {
		t.Fatalf("a path is not an id: %v", err)
	}
	if _, err := NewReader(filepath.Join(dir, "missing"), nil).SessionTokens(id); err == nil {
		t.Fatal("no logs folder, no session")
	}
}

func TestReadErrors(t *testing.T) {
	if _, err := NewReader(filepath.Join(t.TempDir(), "missing"), nil).Stats(now); err == nil {
		t.Fatal("a missing logs folder is an error")
	}

	dir := t.TempDir()
	locked := filepath.Join(dir, "-p", "locked.jsonl")
	write(t, locked, response("a", "1", "m", "/p", now, 1, 0, 0, 0))
	os.Chmod(locked, 0o000)
	t.Cleanup(func() { os.Chmod(locked, 0o644) })
	if _, err := NewReader(dir, nil).Stats(time.Now()); err == nil {
		t.Fatal("an unreadable log is an error")
	}

	dir = t.TempDir()
	id := "abc-123"
	if err := os.MkdirAll(filepath.Join(dir, "-p", id+".jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := NewReader(dir, nil).SessionTokens(id); err == nil {
		t.Fatal("a session log that is a folder cannot be read")
	}
}

func TestFolderOf(t *testing.T) {
	roots := []string{"/src", "/src/work"}
	for cwd, want := range map[string]string{
		"/src/work/api/internal": "api",
		"/src/work":              "work",
		"/src/tool":              "tool",
		"/src":                   "src",
		"/srcx/y":                "y",
		"/elsewhere/deep/dir":    "dir",
	} {
		if got := folderOf(cwd, roots); got != want {
			t.Errorf("folderOf(%q) = %q, want %q", cwd, got, want)
		}
	}
}

func TestEqualSharesAreOrderedByName(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "-p", "s.jsonl"),
		response("a", "1", "claude-zeta", "/r/b", now, 0, 0, 0, 10),
		response("b", "2", "claude-alpha", "/r/a", now, 0, 0, 0, 10))
	s, err := NewReader(dir, []string{"/r"}).Stats(now)
	if err != nil {
		t.Fatal(err)
	}
	if s.Models[0].Name != "alpha" || s.Folders[0].Name != "a" {
		t.Fatalf("models %v folders %v", s.Models, s.Folders)
	}
}

func TestReadsOnFromWhereItStopped(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "-p", "s.jsonl")
	write(t, log, response("a", "1", "m", "/p", now, 0, 0, 0, 5), `{"partial":`)
	r := NewReader(dir, nil)
	if _, err := r.Stats(now); err != nil {
		t.Fatal(err)
	}
	whole := int64(len(response("a", "1", "m", "/p", now, 0, 0, 0, 5)))
	if r.offsets[log] != whole {
		t.Fatalf("offset %d, want %d: the next read starts after the last complete line", r.offsets[log], whole)
	}
}

func TestFolderOfIgnoresRootOrder(t *testing.T) {
	if got := folderOf("/src/work/api", []string{"/src/work", "/src"}); got != "api" {
		t.Fatalf("the longest root wins whatever the order: %q", got)
	}
}

func TestOldResponsesAreForgotten(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "p", "s1.jsonl"),
		response("m1", "r1", "claude-opus-5", "/src", now.Add(-48*time.Hour), 1, 1, 1, 1),
		response("m2", "r2", "claude-opus-5", "/src", now.Add(-23*time.Hour), 2, 2, 2, 2))
	r := NewReader(dir, nil)
	if s, err := r.Stats(now); err != nil || s.Tokens != 8 {
		t.Fatalf("tokens %d %v", s.Tokens, err)
	}
	if _, ok := r.seen["m2/r2"]; !ok || len(r.seen) != 1 {
		t.Fatalf("only the last day's responses are remembered: %v", r.seen)
	}
	if s, err := r.Stats(now.Add(24 * time.Hour)); err != nil || s.Tokens != 0 {
		t.Fatalf("tokens %d %v", s.Tokens, err)
	}
	if len(r.seen) != 0 {
		t.Fatalf("seen = %v", r.seen)
	}
}

func TestAResponseInTwoLogsCountsOnce(t *testing.T) {
	dir := t.TempDir()
	same := response("m1", "r1", "claude-opus-5", "/src", now.Add(-time.Hour), 1, 2, 3, 4)
	write(t, filepath.Join(dir, "p", "s1.jsonl"), same)
	write(t, filepath.Join(dir, "p", "s2.jsonl"), same)
	r := NewReader(dir, nil)
	for range 2 {
		if s, err := r.Stats(now); err != nil || s.Tokens != 10 {
			t.Fatalf("tokens %d %v", s.Tokens, err)
		}
	}
}
