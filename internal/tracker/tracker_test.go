package tracker

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// clickUpServer fakes ClickUp's API: user 7 in workspace 90, with 101 open tasks on
// page 0 (so cutie must read page 1) and, on page 1, a done task and a closed one.
func clickUpServer(t *testing.T, userFails *int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "pk_test" {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"err":"Token invalid","ECODE":"OAUTH_025"}`)
			return
		}
		switch r.URL.Path {
		case "/user":
			if *userFails > 0 {
				*userFails--
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			fmt.Fprint(w, `{"user":{"id":7}}`)
		case "/team":
			fmt.Fprint(w, `{"teams":[{"id":"90"}]}`)
		case "/team/90/space":
			fmt.Fprint(w, `{"spaces":[{"id":"S1","name":"Product"}]}`)
		case "/team/90/task":
			if got := r.URL.Query().Get("assignees[]"); got != "7" {
				t.Errorf("assignees[] = %q, want your user ID 7", got)
			}
			var tasks []map[string]any
			last := r.URL.Query().Get("page") == "1"
			if !last {
				for i := range 101 {
					tasks = append(tasks, map[string]any{"id": fmt.Sprintf("p0t%d", i), "status": map[string]any{"type": "open"}})
				}
				tasks[0] = map[string]any{
					"id": "86abc12", "name": "Invoice PDF", "url": "https://app.clickup.com/t/86abc12",
					"status":   map[string]any{"status": "in progress", "type": "custom"},
					"priority": map[string]any{"id": "2", "priority": "high"}, "date_updated": "1765800000000",
					"list": map[string]any{"id": "L1", "name": "Billing"}, "folder": map[string]any{"id": "F1", "name": "hidden", "hidden": true},
					"space": map[string]any{"id": "S1"}, "tags": []any{map[string]any{"name": "backend"}}, // tasks carry no space name
				}
				tasks[1]["custom_id"] = "DEV-42"
				tasks[1]["parent"] = "86abc12"
				tasks[1]["orderindex"] = "10001797333609.19159800000000000000000000000000" // as ClickUp sends it
			} else {
				tasks = []map[string]any{
					{"id": "done1", "status": map[string]any{"type": "done"}},
					{"id": "closed1", "status": map[string]any{"type": "closed"}},
					{"id": "open2", "status": map[string]any{"type": "open"}},
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"tasks": tasks, "last_page": last})
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	}))
}

func TestClickUpListsOpenTasksAcrossPages(t *testing.T) {
	fails := 0
	srv := clickUpServer(t, &fails)
	defer srv.Close()
	c := NewClickUp("pk_test")
	c.base = srv.URL

	tasks, err := c.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 102 { // 101 on page 0, then open2; done1 and closed1 are left out
		t.Fatalf("got %d tasks, want 102", len(tasks))
	}
	for _, x := range tasks {
		if x.ID == "done1" || x.ID == "closed1" {
			t.Errorf("finished task %s listed", x.ID)
		}
	}
	first := tasks[0]
	if first.Ref != "CU-86abc12" || !first.Started || first.Priority != 2 || first.Group != "Billing" {
		t.Errorf("task = %+v, want ref CU-86abc12, started, priority 2, group Billing", first)
	}
	// A list outside any folder sits in a hidden folder, which must not match a mapping.
	if got := strings.Join(first.Places, ","); got != "L1,Billing,S1,Product" {
		t.Errorf("places = %s, want the list then the space, no hidden folder", got)
	}
	if first.UpdatedAt.UnixMilli() != 1765800000000 {
		t.Errorf("updated = %v, want ClickUp's millisecond time", first.UpdatedAt)
	}
	if tasks[1].Ref != "DEV-42" || tasks[2].Ref != "CU-p0t2" {
		t.Errorf("refs = %s, %s: want the custom ID when set, else CU-<id>", tasks[1].Ref, tasks[2].Ref)
	}
	if tasks[1].Parent != "86abc12" || tasks[1].Order < 10001797333609 || tasks[1].Order > 10001797333610 || first.Parent != "" {
		t.Errorf("subtask parent %q order %v, top-level parent %q: want 86abc12, ClickUp's orderindex, none", tasks[1].Parent, tasks[1].Order, first.Parent)
	}
}

func TestClickUpRetriesWhoAfterAFailure(t *testing.T) {
	fails := 1
	srv := clickUpServer(t, &fails)
	defer srv.Close()
	c := NewClickUp("pk_test")
	c.base = srv.URL

	if _, err := c.Tasks(); err == nil {
		t.Fatal("first poll: want the /user failure")
	}
	if _, err := c.Tasks(); err != nil {
		t.Fatalf("second poll: %v, want it to recover once ClickUp answers", err)
	}
}

func TestClickUpReportsItsErrorMessage(t *testing.T) {
	fails := 0
	srv := clickUpServer(t, &fails)
	defer srv.Close()
	c := NewClickUp("pk_wrong")
	c.base = srv.URL

	_, err := c.Tasks()
	if err == nil || !strings.Contains(err.Error(), "ClickUp: 401") || !strings.Contains(err.Error(), "Token invalid") {
		t.Fatalf("err = %v, want ClickUp's status and message", err)
	}
}

// linearServer fakes Linear: two pages of one issue each, the second issue without
// project or creator.
func linearServer(t *testing.T, fail string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "lin_api_test" {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"errors":[{"message":"Authentication required, not authenticated"}]}`)
			return
		}
		if fail != "" {
			fmt.Fprintf(w, `{"errors":[{"message":%q}]}`, fail)
			return
		}
		var req struct {
			Variables struct {
				After *string `json:"after"`
			} `json:"variables"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		issue := `{"id":"u1","identifier":"ENG-123","title":"Rate limits","url":"https://linear.app/acme/issue/ENG-123",
			"priority":1,"updatedAt":"2026-12-15T08:00:00Z","dueDate":"2026-12-20",
			"state":{"name":"In Progress","type":"started"},"team":{"key":"ENG","name":"Engineering"},
			"project":{"name":"API v2"},"labels":{"nodes":[{"name":"backend"}]},"creator":{"displayName":"maya"}}`
		page := `{"hasNextPage":true,"endCursor":"c1"}`
		if req.Variables.After != nil {
			if *req.Variables.After != "c1" {
				t.Errorf("after = %q, want the first page's end cursor", *req.Variables.After)
			}
			issue = `{"id":"u2","identifier":"WEB-7","title":"Dark mode","state":{"name":"Todo","type":"unstarted"},
				"team":{"key":"WEB","name":"Web"},"project":null,"labels":{"nodes":[]},"creator":null,
				"parent":{"id":"u1"},"subIssueSortOrder":-12.5}`
			page = `{"hasNextPage":false,"endCursor":"c2"}`
		}
		fmt.Fprintf(w, `{"data":{"viewer":{"assignedIssues":{"nodes":[%s],"pageInfo":%s}}}}`, issue, page)
	}))
}

func TestLinearListsIssuesAcrossPages(t *testing.T) {
	srv := linearServer(t, "")
	defer srv.Close()
	l := NewLinear("lin_api_test")
	l.url = srv.URL

	tasks, err := l.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2 (one per page)", len(tasks))
	}
	a, b := tasks[0], tasks[1]
	if a.Ref != "ENG-123" || !a.Started || a.Priority != 1 || a.Group != "ENG" || a.Creator != "maya" {
		t.Errorf("first = %+v", a)
	}
	if got := strings.Join(a.Places, ","); got != "API v2,ENG,Engineering" {
		t.Errorf("places = %s, want project, team key, team name", got)
	}
	if a.Due.Format("2006-01-02") != "2026-12-20" {
		t.Errorf("due = %v", a.Due)
	}
	if b.Started || b.Creator != "" || strings.Join(b.Places, ",") != "WEB,Web" || !b.Due.IsZero() {
		t.Errorf("second = %+v: want to do, no creator, no project, no due date", b)
	}
	if a.Parent != "" || b.Parent != "u1" || b.Order != -12.5 {
		t.Errorf("parents %q, %q, order %v: want none, u1 (the sub-issue's parent), -12.5", a.Parent, b.Parent, b.Order)
	}
}

func TestLinearReportsGraphQLErrors(t *testing.T) {
	srv := linearServer(t, "Query too complex")
	defer srv.Close()
	l := NewLinear("lin_api_test")
	l.url = srv.URL
	if _, err := l.Tasks(); err == nil || err.Error() != "Linear: Query too complex" {
		t.Fatalf("err = %v, want Linear's message", err)
	}

	l = NewLinear("lin_api_wrong")
	l.url = srv.URL
	if _, err := l.Tasks(); err == nil || !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "Authentication required") {
		t.Fatalf("err = %v, want the 401 and Linear's message", err)
	}
}
