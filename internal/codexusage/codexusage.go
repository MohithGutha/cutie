// Package codexusage reads ChatGPT/Codex plan usage (rate-limit windows) from
// the locally installed Codex CLI.
//
// Source: the `codex app-server` JSON-RPC protocol over stdio (documented by
// `codex app-server generate-json-schema`; method `account/rateLimits/read`).
// Cutie never reads ~/.codex/auth.json or any token; the Codex process uses
// its own credentials and may refresh them itself. If Codex is not installed
// or not signed in (or its token has expired) the functions return
// ErrUnavailable / ErrNotAuthenticated instead of fabricating data.
package codexusage

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

var (
	// ErrUnavailable means the codex binary could not be started.
	ErrUnavailable = errors.New("codex CLI unavailable")
	// ErrNotAuthenticated means Codex is installed but has no valid ChatGPT login.
	ErrNotAuthenticated = errors.New("codex is not signed in (run `codex login`)")
)

// RPCError is a JSON-RPC error returned by the Codex app server.
type RPCError struct {
	Code    int
	Message string
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("codex app-server error %d: %s", e.Code, e.Message)
}

// Window is one rate-limit window (e.g. 5-hour or weekly).
type Window struct {
	UsedPercent    int
	WindowDuration time.Duration // zero when unknown
	ResetsAt       time.Time     // zero when unknown
}

// Credits describes the account's credit balance.
type Credits struct {
	HasCredits bool
	Unlimited  bool
	Balance    string // empty when unknown
}

// Bucket is the usage of one metered limit (e.g. "codex").
type Bucket struct {
	LimitID   string
	LimitName string
	PlanType  string
	Primary   *Window
	Secondary *Window
	Credits   *Credits
	// ReachedType is the backend's rate_limit_reached type, empty when not reached.
	ReachedType string
}

// Usage is a snapshot of Codex usage.
type Usage struct {
	AccountID string
	// Default is the backward-compatible single-bucket view.
	Default Bucket
	// ByLimitID is the multi-bucket view, nil when the backend omits it.
	ByLimitID map[string]Bucket
	// OrdinaryUsageAllowed is nil when the backend did not say.
	OrdinaryUsageAllowed *bool
}

type rpcMessage struct {
	ID     *int            `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params any             `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type wireWindow struct {
	UsedPercent        *int   `json:"usedPercent"`
	WindowDurationMins *int64 `json:"windowDurationMins"`
	ResetsAt           *int64 `json:"resetsAt"`
}

type wireCredits struct {
	HasCredits bool    `json:"hasCredits"`
	Unlimited  bool    `json:"unlimited"`
	Balance    *string `json:"balance"`
}

type wireBucket struct {
	LimitID     *string      `json:"limitId"`
	LimitName   *string      `json:"limitName"`
	PlanType    *string      `json:"planType"`
	Primary     *wireWindow  `json:"primary"`
	Secondary   *wireWindow  `json:"secondary"`
	Credits     *wireCredits `json:"credits"`
	ReachedType *string      `json:"rateLimitReachedType"`
}

type wireUsage struct {
	AccountID            *string               `json:"accountId"`
	OrdinaryUsageAllowed *bool                 `json:"ordinaryUsageAllowed"`
	RateLimits           wireBucket            `json:"rateLimits"`
	RateLimitsByLimitID  map[string]wireBucket `json:"rateLimitsByLimitId"`
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (w *wireWindow) convert() *Window {
	if w == nil || w.UsedPercent == nil {
		return nil
	}
	out := &Window{UsedPercent: *w.UsedPercent}
	if w.WindowDurationMins != nil {
		out.WindowDuration = time.Duration(*w.WindowDurationMins) * time.Minute
	}
	if w.ResetsAt != nil {
		out.ResetsAt = time.Unix(*w.ResetsAt, 0)
	}
	return out
}

func (b wireBucket) convert() Bucket {
	out := Bucket{
		LimitID:     str(b.LimitID),
		LimitName:   str(b.LimitName),
		PlanType:    str(b.PlanType),
		Primary:     b.Primary.convert(),
		Secondary:   b.Secondary.convert(),
		ReachedType: str(b.ReachedType),
	}
	if b.Credits != nil {
		out.Credits = &Credits{HasCredits: b.Credits.HasCredits, Unlimited: b.Credits.Unlimited, Balance: str(b.Credits.Balance)}
	}
	return out
}

func parseUsage(raw json.RawMessage) (*Usage, error) {
	var w wireUsage
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, fmt.Errorf("decode codex rate limits: %w", err)
	}
	u := &Usage{AccountID: str(w.AccountID), Default: w.RateLimits.convert(), OrdinaryUsageAllowed: w.OrdinaryUsageAllowed}
	if w.RateLimitsByLimitID != nil {
		u.ByLimitID = make(map[string]Bucket, len(w.RateLimitsByLimitID))
		for k, v := range w.RateLimitsByLimitID {
			u.ByLimitID[k] = v.convert()
		}
	}
	return u, nil
}

func classifyRPCError(code int, msg string) error {
	if strings.Contains(msg, "401") || strings.Contains(strings.ToLower(msg), "unauthorized") ||
		strings.Contains(strings.ToLower(msg), "not logged in") || strings.Contains(strings.ToLower(msg), "sign in") {
		return fmt.Errorf("%w: %w", ErrNotAuthenticated, &RPCError{Code: code, Message: "authentication failed"})
	}
	return &RPCError{Code: code, Message: "usage request failed"}
}

// Query performs the initialize handshake and account/rateLimits/read over an
// already-connected JSON-RPC line stream (one JSON object per line).
// It returns when the response arrives, ctx is done, or r ends.
func Query(ctx context.Context, r io.Reader, w io.Writer) (*Usage, error) {
	one, two := 1, 2
	type result struct {
		u   *Usage
		err error
	}
	ch := make(chan result, 1)
	go func() {
		br := bufio.NewReaderSize(r, 64*1024)
		for {
			line, err := br.ReadBytes('\n')
			if line = bytes.TrimSpace(line); len(line) > 0 {
				var m rpcMessage
				if json.Unmarshal(line, &m) == nil && m.ID != nil && *m.ID == two {
					if m.Error != nil {
						ch <- result{err: classifyRPCError(m.Error.Code, m.Error.Message)}
						return
					}
					u, perr := parseUsage(m.Result)
					ch <- result{u: u, err: perr}
					return
				}
			}
			if err != nil {
				if errors.Is(err, io.EOF) {
					err = io.ErrUnexpectedEOF
				}
				ch <- result{err: fmt.Errorf("codex app-server closed before responding: %w", err)}
				return
			}
		}
	}()
	enc := json.NewEncoder(w)
	if err := enc.Encode(rpcMessage{ID: &one, Method: "initialize", Params: map[string]any{
		"clientInfo": map[string]string{"name": "cutie", "version": "0"},
	}}); err != nil {
		return nil, err
	}
	if err := enc.Encode(rpcMessage{Method: "initialized"}); err != nil {
		return nil, err
	}
	if err := enc.Encode(rpcMessage{ID: &two, Method: "account/rateLimits/read", Params: map[string]any{
		"excludeResetCreditDetails": true,
	}}); err != nil {
		return nil, err
	}

	select {
	case res := <-ch:
		return res.u, res.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Fetch starts `codex app-server` (stdio), queries usage and stops it.
// codexBin may be empty to use "codex" from PATH.
func Fetch(ctx context.Context, codexBin string) (*Usage, error) {
	if codexBin == "" {
		codexBin = "codex"
	}
	path, err := exec.LookPath(codexBin)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	cmd := exec.CommandContext(ctx, path, "app-server", "--stdio")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	// stderr (logs) is discarded: cmd.Stderr nil -> /dev/null.
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	return Query(ctx, stdout, stdin)
}
