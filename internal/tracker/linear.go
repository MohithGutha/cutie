package tracker

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// linearPages caps the pages of 100 issues read per refresh.
const linearPages = 5

// LinearFetcher loads your open Linear issues through Linear's GraphQL API with a
// personal API key (Settings → Account → Security & access).
type LinearFetcher struct {
	key  string
	url  string // https://api.linear.app/graphql; tests point it at a fake server
	http *http.Client
}

func NewLinear(key string) *LinearFetcher {
	return &LinearFetcher{key: key, url: "https://api.linear.app/graphql", http: &http.Client{Timeout: httpTimeout}}
}

// linearQuery lists the issues assigned to you that are not completed or canceled.
const linearQuery = `query($after: String) {
  viewer {
    assignedIssues(first: 100, after: $after, orderBy: updatedAt, filter: { state: { type: { nin: ["completed", "canceled"] } } }) {
      nodes {
        id identifier title url description priority createdAt updatedAt dueDate subIssueSortOrder
        parent { id }
        state { name type }
        team { key name }
        project { name }
        labels(first: 20) { nodes { name } }
        creator { displayName }
      }
      pageInfo { hasNextPage endCursor }
    }
  }
}`

type linearIssue struct {
	ID          string    `json:"id"`
	Identifier  string    `json:"identifier"`
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	Description string    `json:"description"`
	Priority    float64   `json:"priority"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	DueDate     string    `json:"dueDate"` // a date without time, e.g. 2026-12-20
	State       struct {
		Name string `json:"name"`
		Type string `json:"type"` // triage, backlog, unstarted or started here
	} `json:"state"`
	Team struct {
		Key  string `json:"key"`
		Name string `json:"name"`
	} `json:"team"`
	Project *struct {
		Name string `json:"name"`
	} `json:"project"`
	Labels struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	} `json:"labels"`
	Creator *struct {
		DisplayName string `json:"displayName"`
	} `json:"creator"`
	Parent *struct {
		ID string `json:"id"`
	} `json:"parent"`
	SubIssueSortOrder float64 `json:"subIssueSortOrder"`
}

// Tasks lists the open issues assigned to you.
func (l *LinearFetcher) Tasks() ([]Task, error) {
	var out []Task
	var after *string
	for range linearPages {
		body := map[string]any{"query": linearQuery, "variables": map[string]any{"after": after}}
		var res struct {
			Data struct {
				Viewer struct {
					AssignedIssues struct {
						Nodes    []linearIssue `json:"nodes"`
						PageInfo struct {
							HasNextPage bool   `json:"hasNextPage"`
							EndCursor   string `json:"endCursor"`
						} `json:"pageInfo"`
					} `json:"assignedIssues"`
				} `json:"viewer"`
			} `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		if err := call(l.http, Linear, http.MethodPost, l.url, l.key, body, &res); err != nil {
			return nil, err
		}
		if len(res.Errors) > 0 {
			msgs := make([]string, len(res.Errors))
			for i, e := range res.Errors {
				msgs[i] = e.Message
			}
			return nil, fmt.Errorf("Linear: %s", strings.Join(msgs, "; "))
		}
		page := res.Data.Viewer.AssignedIssues
		for _, r := range page.Nodes {
			out = append(out, convertLinear(r))
		}
		if !page.PageInfo.HasNextPage {
			break
		}
		after = &page.PageInfo.EndCursor
	}
	return out, nil
}

func convertLinear(r linearIssue) Task {
	t := Task{
		Source: Linear, ID: r.ID, Ref: r.Identifier, Title: r.Title, URL: r.URL,
		Status: r.State.Name, Started: r.State.Type == "started", Priority: int(r.Priority),
		Group: r.Team.Key, Description: r.Description, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		Order: r.SubIssueSortOrder,
	}
	if r.Parent != nil {
		t.Parent = r.Parent.ID
	}
	t.Due, _ = time.ParseInLocation(time.DateOnly, r.DueDate, time.Local)
	if r.Creator != nil {
		t.Creator = r.Creator.DisplayName
	}
	for _, lb := range r.Labels.Nodes {
		t.Labels = append(t.Labels, lb.Name)
	}
	if r.Project != nil {
		t.Places = append(t.Places, r.Project.Name)
	}
	t.Places = append(t.Places, r.Team.Key, r.Team.Name)
	return t
}
