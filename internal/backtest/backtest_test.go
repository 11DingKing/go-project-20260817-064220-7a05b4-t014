package backtest

import (
	"context"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/household/goldcalc/internal/clean"
	"github.com/household/goldcalc/internal/config"
)

func mkCleaned(prices []float64) clean.CleanedSeries {
	n := len(prices)
	dates := make([]time.Time, n)
	for i := range dates {
		dates[i] = time.Date(2024, 1, 2+i, 0, 0, 0, 0, time.UTC)
	}
	return clean.CleanedSeries{
		Dates:        dates,
		Prices:       prices,
		Missing:      make([]bool, n),
		Skipped:      make([]bool, n),
		Interpolated: make([]bool, n),
	}
}

func baseCfg() config.Config {
	return config.Config{
		ObservationWindow:  3,
		HoldingPeriod:      3,
		PurchaseMethod:     config.MethodOneTime,
		FeeRate:            0,
		Principal:          100,
		TradingDaysPerYear: 252,
		JumpThreshold:      0.2,
		MaxGapDays:         3,
	}
}

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestOneTimeRisingComputed(t *testing.T) {
	cs := mkCleaned([]float64{100, 110, 120, 130})
	e, _ := New(baseCfg())
	rep, err := e.Run(context.Background(), cs)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Windows[0].Status != StatusComputed {
		t.Fatalf("expected first window computed, got %+v", rep.Windows[0])
	}
	if rep.Summary.Computed != 1 {
		t.Fatalf("expected exactly 1 computed window, got %d", rep.Summary.Computed)
	}
	w := rep.Windows[0]
	if !approx(w.PeriodReturn, 0.3) {
		t.Fatalf("period return=%v", w.PeriodReturn)
	}
	if w.MaxDrawdown != 0 {
		t.Fatalf("expected 0 drawdown for monotonic, got %v", w.MaxDrawdown)
	}
	if len(w.NetValue) != 4 || !approx(w.NetValue[0].Value, 1.0) || !approx(w.NetValue[3].Value, 1.3) {
		t.Fatalf("net value curve wrong: %+v", w.NetValue)
	}
	if rep.Summary.Computed != 1 {
		t.Fatalf("summary computed=%d", rep.Summary.Computed)
	}
}

func TestOneTimeFlatZeroMetrics(t *testing.T) {
	cs := mkCleaned([]float64{100, 100, 100, 100})
	e, _ := New(baseCfg())
	rep, _ := e.Run(context.Background(), cs)
	w := rep.Windows[0]
	if w.PeriodReturn != 0 || w.MaxDrawdown != 0 || w.AnnualizedVol != 0 {
		t.Fatalf("expected all-zero metrics, got ret=%v dd=%v vol=%v", w.PeriodReturn, w.MaxDrawdown, w.AnnualizedVol)
	}
}

func TestDCAFlat(t *testing.T) {
	cfg := baseCfg()
	cfg.PurchaseMethod = config.MethodDCA
	cfg.Principal = 300
	cs := mkCleaned([]float64{100, 100, 100, 100})
	e, _ := New(cfg)
	rep, _ := e.Run(context.Background(), cs)
	w := rep.Windows[0]
	if !approx(w.PeriodReturn, 0) {
		t.Fatalf("DCA flat return=%v", w.PeriodReturn)
	}
	for i, p := range w.NetValue {
		if !approx(p.Value, 1.0) {
			t.Fatalf("DCA flat nv[%d]=%v", i, p.Value)
		}
	}
}

func TestDCAEqualsOneTimeAtH1(t *testing.T) {
	cs := mkCleaned([]float64{100, 120})
	cfg := baseCfg()
	cfg.HoldingPeriod = 1
	cfg.ObservationWindow = 1
	e1, _ := New(cfg)
	r1, _ := e1.Run(context.Background(), cs)
	cfg.PurchaseMethod = config.MethodDCA
	cfg.Principal = 100
	e2, _ := New(cfg)
	r2, _ := e2.Run(context.Background(), cs)
	if !approx(r1.Windows[0].PeriodReturn, r2.Windows[0].PeriodReturn) {
		t.Fatalf("one_time vs dca at H=1 differ: %v vs %v", r1.Windows[0].PeriodReturn, r2.Windows[0].PeriodReturn)
	}
}

func TestSkippedWindowMarked(t *testing.T) {
	cs := mkCleaned([]float64{100, 110, 120, 130})
	cs.Skipped[1] = true // gap overlaps the hold
	e, _ := New(baseCfg())
	rep, _ := e.Run(context.Background(), cs)
	if rep.Windows[0].Status != StatusSkipped || rep.Windows[0].Reason == "" {
		t.Fatalf("expected skipped window with reason, got %+v", rep.Windows[0])
	}
	if rep.Summary.Skipped != 1 || rep.Summary.Computed != 0 {
		t.Fatalf("summary wrong: %+v", rep.Summary)
	}
}

func TestInsufficientTrailingWindow(t *testing.T) {
	// n=5, W=3, H=3 -> window 0 computed (0..3), window 1 insufficient.
	cs := mkCleaned([]float64{100, 110, 120, 130, 140})
	e, _ := New(baseCfg())
	rep, _ := e.Run(context.Background(), cs)
	if len(rep.Windows) != 2 {
		t.Fatalf("expected 2 windows, got %d", len(rep.Windows))
	}
	if rep.Windows[1].Status != StatusInsufficient {
		t.Fatalf("expected trailing insufficient, got %s", rep.Windows[1].Status)
	}
	if rep.Summary.Insufficient != 1 || rep.Summary.Computed != 1 {
		t.Fatalf("summary wrong: %+v", rep.Summary)
	}
}

func TestContextCancellationStopsEarly(t *testing.T) {
	// long series producing many windows
	prices := make([]float64, 9000)
	for i := range prices {
		prices[i] = 100
	}
	cs := mkCleaned(prices)
	e, _ := New(baseCfg())
	full, _ := e.Run(context.Background(), cs)
	if len(full.Windows) <= 1 || full.Summary.Cancelled {
		t.Fatalf("baseline run should have many windows, got %d", len(full.Windows))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // pre-cancelled
	rep, err := e.Run(ctx, cs)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Summary.Cancelled {
		t.Fatal("expected Cancelled=true for pre-cancelled context")
	}
	if len(rep.Windows) >= len(full.Windows) {
		t.Fatalf("expected fewer windows than full (%d), got %d", len(full.Windows), len(rep.Windows))
	}
}

func TestInvalidConfigRejected(t *testing.T) {
	cfg := baseCfg()
	cfg.HoldingPeriod = 99
	if _, err := New(cfg); err == nil {
		t.Fatal("expected error for holding>window")
	}
}

func TestRunEmptySeries(t *testing.T) {
	e, _ := New(baseCfg())
	if _, err := e.Run(context.Background(), clean.CleanedSeries{}); err == nil {
		t.Fatal("expected error for empty series")
	}
}

func TestRunDeterministic(t *testing.T) {
	cs := mkCleaned([]float64{100, 110, 95, 120, 130, 80, 100, 110, 125, 140, 90, 130})
	e, _ := New(baseCfg())
	r1, _ := e.Run(context.Background(), cs)
	r2, _ := e.Run(context.Background(), cs)
	if !reflect.DeepEqual(r1, r2) {
		t.Fatal("backtest is not deterministic")
	}
}
