package github

import (
	"encoding/json"
	"testing"
)

func TestListReviewerCompleteness(t *testing.T) {
	cases := []struct {
		name, payload string
		complete      bool
	}{
		{"complete", `{"reviewRequests":{"pageInfo":{"hasNextPage":false},"nodes":[{"requestedReviewer":{"__typename":"User","login":"maya"}}]},"latestReviews":{"pageInfo":{"hasNextPage":false},"nodes":[]}}`, true},
		{"more requests", `{"reviewRequests":{"pageInfo":{"hasNextPage":true},"nodes":[]},"latestReviews":{"pageInfo":{"hasNextPage":false},"nodes":[]}}`, false},
		{"missing page information", `{"reviewRequests":{"nodes":[]},"latestReviews":{"pageInfo":{"hasNextPage":false},"nodes":[]}}`, false},
		{"missing requested reviewer", `{"reviewRequests":{"pageInfo":{"hasNextPage":false},"nodes":[{"requestedReviewer":null}]},"latestReviews":{"pageInfo":{"hasNextPage":false},"nodes":[]}}`, false},
		{"missing review author", `{"reviewRequests":{"pageInfo":{"hasNextPage":false},"nodes":[]},"latestReviews":{"pageInfo":{"hasNextPage":false},"nodes":[{"state":"APPROVED","author":null}]}}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var raw rawPR
			if err := json.Unmarshal([]byte(tc.payload), &raw); err != nil {
				t.Fatal(err)
			}
			got := convert(raw, "you", false, false)
			if got.ReviewersComplete != tc.complete {
				t.Fatalf("complete=%v, want %v", got.ReviewersComplete, tc.complete)
			}
		})
	}
}
