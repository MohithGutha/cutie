// Package usage holds the 24-hour usage summary every usage source (omp, Claude Code's
// own logs) reports in.
package usage

// Stats is the last 24 hours of model usage.
type Stats struct {
	Cost         float64 // dollars; -1 when the source has no prices
	Tokens       int64
	HourlyTokens []int64 // oldest first
	Models       []Share // largest first
	Folders      []Share // largest first
}

// Share is one model's or folder's part of Stats, in dollars and tokens. A source fills
// what it knows: omp gives Cost, Claude Code's logs give Tokens (with Cost -1).
type Share struct {
	Name   string
	Cost   float64
	Tokens int64
}

// Priced reports whether s has dollar amounts; without them, shares are compared by tokens.
func (s Stats) Priced() bool { return s.Cost >= 0 }
