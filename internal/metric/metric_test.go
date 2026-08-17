package metric

import (
	"math"
	"testing"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestReturns(t *testing.T) {
	r := Returns([]float64{100, 110, 99})
	if len(r) != 2 {
		t.Fatalf("len=%d", len(r))
	}
	if !approx(r[0], 0.1) || !approx(r[1], -0.1) {
		t.Fatalf("returns=%v", r)
	}
	if Returns([]float64{100}) != nil {
		t.Fatal("single value should yield nil")
	}
}

func TestStdDev(t *testing.T) {
	// sample stddev of [-1,0,1] = 1
	if got := StdDev([]float64{-1, 0, 1}); !approx(got, 1.0) {
		t.Fatalf("stddev=%v", got)
	}
	if StdDev([]float64{5}) != 0 {
		t.Fatal("single sample stddev should be 0")
	}
}

func TestPeriodReturn(t *testing.T) {
	if got := PeriodReturn(100, 120); !approx(got, 0.2) {
		t.Fatalf("got %v", got)
	}
	if got := PeriodReturn(0, 10); got != 0 {
		t.Fatalf("non-positive start should yield 0, got %v", got)
	}
}

func TestAnnualizedVolatility(t *testing.T) {
	// daily returns all equal -> stddev 0 -> vol 0
	if got := AnnualizedVolatility([]float64{0.01, 0.01, 0.01}, 252); got != 0 {
		t.Fatalf("expected 0 vol, got %v", got)
	}
	// stddev 1 annualised over 252 days = sqrt(252)
	if got := AnnualizedVolatility([]float64{-1, 0, 1}, 252); !approx(got, math.Sqrt(252)) {
		t.Fatalf("got %v", got)
	}
}

func TestMaxDrawdown(t *testing.T) {
	// 100 -> 120 -> 90 -> 95 : peak 120, trough 90 -> dd 0.25
	if got := MaxDrawdown([]float64{100, 120, 90, 95}); !approx(got, 0.25) {
		t.Fatalf("got %v", got)
	}
	if got := MaxDrawdown([]float64{100}); got != 0 {
		t.Fatalf("single value dd should be 0, got %v", got)
	}
	dd := DrawdownSeries([]float64{100, 120, 90})
	if !approx(dd[2], 0.25) {
		t.Fatalf("drawdown series[2]=%v", dd[2])
	}
}
