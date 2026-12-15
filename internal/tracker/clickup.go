package tracker

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// clickUpPages caps the pages of 100 tasks read per workspace and refresh.
const clickUpPages = 5

// ClickUpFetcher loads your open tasks from every ClickUp workspace your token reaches,
// through ClickUp's API v2 with a personal token (Settings → Apps). Like every
// backend call, Tasks runs one poll at a time, so its cache needs no lock.
type ClickUpFetcher struct {
	token string
	base  string // https://api.clickup.com/api/v2; tests point it at a fake server
	http  *http.Client

	// Who you are, your workspaces and their spaces' names (tasks carry only the space
	// ID), read on the first poll that succeeds.
	user   int
	teams  []string
	spaces map[string]string // space ID → name
}

func NewClickUp(token string) *ClickUpFetcher {
	return &ClickUpFetcher{token: token, base: "https://api.clickup.com/api/v2", http: &http.Client{Timeout: httpTimeout}}
}

func (c *ClickUpFetcher) get(path string, q url.Values, out any) error {
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return call(c.http, ClickUp, http.MethodGet, u, c.token, nil, out)
}

// who reads your user ID, workspace IDs and space names once; a failed read is retried
// next poll. Spaces made later show by ID only until cutie restarts.
func (c *ClickUpFetcher) who() error {
	if c.user != 0 {
		return nil
	}
	var u struct {
		User struct {
			ID int `json:"id"`
		} `json:"user"`
	}
	if err := c.get("/user", nil, &u); err != nil {
		return err
	}
	var t struct {
		Teams []struct {
			ID string `json:"id"`
		} `json:"teams"`
	}
	if err := c.get("/team", nil, &t); err != nil {
		return err
	}
	c.teams, c.spaces = nil, map[string]string{}
	for _, x := range t.Teams {
		c.teams = append(c.teams, x.ID)
		var s struct {
			Spaces []clickUpPlace `json:"spaces"`
		}
		if err := c.get(fmt.Sprintf("/team/%s/space", x.ID), nil, &s); err != nil {
			return err
		}
		for _, sp := range s.Spaces {
			c.spaces[sp.ID] = sp.Name
		}
	}
	c.user = u.User.ID
	return nil
}

type clickUpTask struct {
	ID          string `json:"id"`
	CustomID    string `json:"custom_id"`
	Name        string `json:"name"`
	TextContent string `json:"text_content"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Status      struct {
		Status string `json:"status"`
		Type   string `json:"type"` // open, custom, done or closed
	} `json:"status"`
	Priority *struct {
		ID string `json:"id"`
	} `json:"priority"`
	DateCreated string `json:"date_created"` // Unix milliseconds, as a string
	DateUpdated string `json:"date_updated"`
	DueDate     string `json:"due_date"`
	Creator     struct {
		Username string `json:"username"`
	} `json:"creator"`
	Tags []struct {
		Name string `json:"name"`
	} `json:"tags"`
	List   clickUpPlace `json:"list"`
	Folder struct {
		clickUpPlace
		Hidden bool `json:"hidden"` // a list outside any folder sits in a hidden one
	} `json:"folder"`
	Space clickUpPlace `json:"space"`
	// Parent is the parent task's ID for a subtask, null at the top.
	Parent *string `json:"parent"`
	// OrderIndex is ClickUp's own order, a decimal sent as a string ("10001797333609.19…").
	OrderIndex json.RawMessage `json:"orderindex"`
}

type clickUpPlace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Tasks lists the open tasks and subtasks assigned to you, in all your workspaces.
func (c *ClickUpFetcher) Tasks() ([]Task, error) {
	if err := c.who(); err != nil {
		return nil, err
	}
	var out []Task
	for _, team := range c.teams {
		for page := range clickUpPages {
			q := url.Values{
				"assignees[]":    {strconv.Itoa(c.user)},
				"subtasks":       {"true"},
				"include_closed": {"false"},
				"order_by":       {"updated"},
				"page":           {strconv.Itoa(page)},
			}
			var res struct {
				Tasks    []clickUpTask `json:"tasks"`
				LastPage bool          `json:"last_page"`
			}
			if err := c.get(fmt.Sprintf("/team/%s/task", team), q, &res); err != nil {
				return nil, err
			}
			for _, r := range res.Tasks {
				if r.Status.Type != "done" && r.Status.Type != "closed" {
					out = append(out, convertClickUp(r, c.spaces[r.Space.ID]))
				}
			}
			if res.LastPage || len(res.Tasks) < 100 {
				break
			}
		}
	}
	return out, nil
}

// convertClickUp makes a Task of r, whose space is called space.
func convertClickUp(r clickUpTask, space string) Task {
	t := Task{
		Source: ClickUp, ID: r.ID, Ref: "CU-" + r.ID, Title: r.Name, URL: r.URL,
		Status: r.Status.Status, Started: r.Status.Type == "custom",
		Group: r.List.Name, Creator: r.Creator.Username, Description: r.TextContent,
		CreatedAt: unixMillis(r.DateCreated), UpdatedAt: unixMillis(r.DateUpdated), Due: unixMillis(r.DueDate),
	}
	if r.CustomID != "" {
		t.Ref = r.CustomID
	}
	if t.Description == "" {
		t.Description = r.Description
	}
	if r.Parent != nil {
		t.Parent = *r.Parent
	}
	t.Order, _ = strconv.ParseFloat(strings.Trim(string(r.OrderIndex), `"`), 64)
	if r.Priority != nil {
		t.Priority, _ = strconv.Atoi(r.Priority.ID)
	}
	for _, tag := range r.Tags {
		t.Labels = append(t.Labels, tag.Name)
	}
	places := []string{r.List.ID, r.List.Name}
	if !r.Folder.Hidden {
		places = append(places, r.Folder.ID, r.Folder.Name)
	}
	for _, p := range append(places, r.Space.ID, space) {
		if p != "" {
			t.Places = append(t.Places, p)
		}
	}
	return t
}

// unixMillis reads ClickUp's millisecond timestamps; "" or junk is the zero time.
func unixMillis(s string) time.Time {
	ms, err := strconv.ParseInt(s, 10, 64)
	if err != nil || ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}
