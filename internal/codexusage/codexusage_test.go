package codexusage

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// fakeServer answers the handshake on a pipe pair, replying to id 2 with reply.
func fakeServer(t *testing.T, reply string) (io.Reader, io.Writer) {
	t.Helper()
	cr, cw := io.Pipe() // client -> server
	sr, sw := io.Pipe() // server -> client
	go func() {
		defer sw.Close()
		sc := bufio.NewScanner(cr)
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.Contains(line, `"initialize"`):
				io.WriteString(sw, `{"id":1,"result":{}}`+"\n")
				io.WriteString(sw, `{"method":"remoteControl/status/changed","params":{}}`+"\n")
			case strings.Contains(line, `account/rateLimits/read`):
				io.WriteString(sw, strings.Join(strings.Fields(reply), "")+"\n")
				return
			}
		}
	}()
	return sr, cw
}

func TestQueryParsesUsage(t *testing.T) {
	r, w := fakeServer(t, `{"id":2,"result":{"accountId":"a1","ordinaryUsageAllowed":true,
"rateLimits":{"limitId":"codex","planType":"plus","primary":{"usedPercent":42,"windowDurationMins":300,"resetsAt":1700000000},
"secondary":{"usedPercent":7},"credits":{"hasCredits":true,"unlimited":false,"balance":"5"}},
"rateLimitsByLimitId":{"codex":{"limitId":"codex","primary":{"usedPercent":42}}}}}`)
	u, err := Query(context.Background(), r, w)
	if err != nil {
		t.Fatal(err)
	}
	p := u.Default.Primary
	if p == nil || p.UsedPercent != 42 || p.WindowDuration != 5*time.Hour || p.ResetsAt.Unix() != 1700000000 {
		t.Fatalf("primary = %+v", p)
	}
	if s := u.Default.Secondary; s == nil || s.UsedPercent != 7 || !s.ResetsAt.IsZero() || s.WindowDuration != 0 {
		t.Fatalf("secondary = %+v", s)
	}
	if u.Default.PlanType != "plus" || u.Default.Credits == nil || u.Default.Credits.Balance != "5" {
		t.Fatalf("default = %+v", u.Default)
	}
	if u.OrdinaryUsageAllowed == nil || !*u.OrdinaryUsageAllowed || u.AccountID != "a1" {
		t.Fatalf("usage = %+v", u)
	}
	if _, ok := u.ByLimitID["codex"]; !ok {
		t.Fatal("missing codex bucket")
	}
}

func TestMissingPercentIsNotReportedAsZeroUsage(t *testing.T) {
	r, w := fakeServer(t, `{"id":2,"result":{"rateLimits":{"primary":{"windowDurationMins":300}}}}`)
	u, err := Query(context.Background(), r, w)
	if err != nil {
		t.Fatal(err)
	}
	if u.Default.Primary != nil {
		t.Fatal("missing percent was displayed as a real usage window")
	}
}

func TestQueryUnauthorized(t *testing.T) {
	r, w := fakeServer(t, `{"id":2,"error":{"code":-32603,"message":"failed to fetch codex rate limits: GET https://x failed: 401 Unauthorized; body={\n}"}}`)
	_, err := Query(context.Background(), r, w)
	if !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("err = %v", err)
	}
	var rpc *RPCError
	if !errors.As(err, &rpc) || strings.Contains(rpc.Message, "\n") {
		t.Fatalf("rpc error = %v", rpc)
	}
}

func TestQueryOtherError(t *testing.T) {
	r, w := fakeServer(t, `{"id":2,"error":{"code":-32600,"message":"boom"}}`)
	_, err := Query(context.Background(), r, w)
	var rpc *RPCError
	if !errors.As(err, &rpc) || errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("err = %v", err)
	}
}

func TestQueryServerClosed(t *testing.T) {
	sr, sw := io.Pipe()
	sw.Close()
	_, err := Query(context.Background(), sr, io.Discard)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v", err)
	}
}

func TestFetchMissingBinary(t *testing.T) {
	_, err := Fetch(context.Background(), "/nonexistent/codex-xyz")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
}
