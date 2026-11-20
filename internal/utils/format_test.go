package utils

import (
	"testing"
	"time"
)

func TestTokens(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 950: "950", 12_400: "12K", 210_000_000: "210M", 834_510_117: "835M", 1_234_000_000: "1.2B"} {
		if got := Tokens(n); got != want {
			t.Errorf("Tokens(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestMoney(t *testing.T) {
	for v, want := range map[float64]string{-1: "", 0: "$0.00", 3.125: "$3.12", 99.999: "$100.00", 100: "$100", 1234.5: "$1234"} {
		if got := Money(v); got != want {
			t.Errorf("Money(%v) = %q, want %q", v, got, want)
		}
	}
}

func TestDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{30 * time.Second: "now", 5 * time.Minute: "5m", 3 * time.Hour: "3h", 50 * time.Hour: "2d"} {
		if got := Duration(d); got != want {
			t.Errorf("Duration(%v) = %q, want %q", d, got, want)
		}
	}
	if Ago(time.Time{}) != "" {
		t.Error("Ago(zero) should be empty")
	}
}

func TestClamp(t *testing.T) {
	if Clamp(5, 0, 3) != 3 || Clamp(-1, 0, 3) != 0 || Clamp(2, 4, 1) != 4 {
		t.Fatal("clamp")
	}
}
