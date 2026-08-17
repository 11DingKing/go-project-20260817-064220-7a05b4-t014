package clean

import (
	"math"
	"testing"
	"time"

	"github.com/household/goldcalc/internal/price"
)

func mkSeries(vals []float64) price.Series {
	pts := make([]price.Point, len(vals))
	for i, v := range vals {
		d := time.Date(2024, 1, 2+i, 0, 0, 0, 0, time.UTC)
		if math.IsNaN(v) {
			pts[i] = price.Point{Date: d, Missing: true}
			continue
		}
		pts[i] = price.Point{Date: d, Price: v}
	}
	return price.Series{Points: pts}
}

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestCleanInterpolatesSmallGapLinearly(t *testing.T) {
	// 100, _, _, 108  -> gap of 2 interpolated between 100 and 108.
	s := mkSeries([]float64{100, math.NaN(), math.NaN(), 108})
	c, err := Clean(s, Params{JumpThreshold: 0.2, MaxGapDays: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !approx(c.Prices[1], 100+(108-100)*1.0/3.0) {
		t.Fatalf("prices[1]=%v", c.Prices[1])
	}
	if !approx(c.Prices[2], 100+(108-100)*2.0/3.0) {
		t.Fatalf("prices[2]=%v", c.Prices[2])
	}
	if c.Stats.Interpolated != 2 || !c.InterpolatedAt(1) || !c.InterpolatedAt(2) {
		t.Fatalf("interpolation stats wrong: %+v", c.Stats)
	}
	if c.Stats.Skipped != 0 {
		t.Fatalf("expected no skipped, got %d", c.Stats.Skipped)
	}
}

func TestCleanRemovesAbnormalThenInterpolates(t *testing.T) {
	// 100, 150 (50% jump > 20%), 110 -> remove 150, interpolate to 105.
	s := mkSeries([]float64{100, 150, 110})
	c, err := Clean(s, Params{JumpThreshold: 0.2, MaxGapDays: 3})
	if err != nil {
		t.Fatal(err)
	}
	if c.Stats.Removed != 1 || len(c.Stats.RemovedAt) != 1 || c.Stats.RemovedAt[0] != 1 {
		t.Fatalf("expected index 1 removed, got %+v", c.Stats)
	}
	if !approx(c.Prices[1], 105) {
		t.Fatalf("expected interpolated 105, got %v", c.Prices[1])
	}
	if !c.InterpolatedAt(1) {
		t.Fatalf("expected index 1 interpolated")
	}
}

func TestCleanSkipsLargeGapAndBoundary(t *testing.T) {
	// boundary gap of 4 at start, valid block, then a 4-gap, then a valid end.
	s := mkSeries([]float64{math.NaN(), math.NaN(), math.NaN(), math.NaN(), 100, 110, 120, math.NaN(), math.NaN(), math.NaN(), math.NaN(), 130})
	c, err := Clean(s, Params{JumpThreshold: 0.2, MaxGapDays: 3})
	if err != nil {
		t.Fatal(err)
	}
	if c.Stats.Skipped != 8 {
		t.Fatalf("expected 8 skipped, got %d", c.Stats.Skipped)
	}
	if len(c.Stats.SkippedRanges) != 2 {
		t.Fatalf("expected 2 skipped ranges, got %d", len(c.Stats.SkippedRanges))
	}
	if !c.SkippedAt(0) || !c.SkippedAt(7) || !c.SkippedAt(10) {
		t.Fatalf("skipped indices 0,7,10 should be skipped")
	}
	if c.SkippedAt(4) || c.SkippedAt(5) || c.SkippedAt(11) {
		t.Fatalf("valid indices 4,5,11 should not be skipped")
	}
}

func TestCleanJumpAcrossGapNotFlagged(t *testing.T) {
	// gap between index 0 and 3 means index 3 is a new baseline, not abnormal.
	s := mkSeries([]float64{100, math.NaN(), math.NaN(), 200, 210})
	c, err := Clean(s, Params{JumpThreshold: 0.2, MaxGapDays: 3})
	if err != nil {
		t.Fatal(err)
	}
	if c.Stats.Removed != 0 {
		t.Fatalf("expected no abnormal removal across gap, got %d", c.Stats.Removed)
	}
	// the 2-day gap is interpolated (100 -> 200)
	if c.Stats.Interpolated != 2 {
		t.Fatalf("expected 2 interpolated, got %d", c.Stats.Interpolated)
	}
}

func TestCleanInvalidParams(t *testing.T) {
	s := mkSeries([]float64{100, 110})
	if _, err := Clean(s, Params{JumpThreshold: -0.1, MaxGapDays: 3}); err == nil {
		t.Fatal("expected error for negative jump threshold")
	}
	if _, err := Clean(s, Params{JumpThreshold: 0.2, MaxGapDays: -1}); err == nil {
		t.Fatal("expected error for negative max gap days")
	}
}

func TestCleanDeterministic(t *testing.T) {
	s := mkSeries([]float64{100, 150, math.NaN(), 110, 115, math.NaN(), math.NaN(), math.NaN(), 130})
	c1, _ := Clean(s, Params{JumpThreshold: 0.2, MaxGapDays: 3})
	c2, _ := Clean(s, Params{JumpThreshold: 0.2, MaxGapDays: 3})
	for i := range c1.Prices {
		if c1.Prices[i] != c2.Prices[i] {
			t.Fatalf("non-deterministic price at %d: %v vs %v", i, c1.Prices[i], c2.Prices[i])
		}
	}
	if c1.Stats.Removed != c2.Stats.Removed || c1.Stats.Interpolated != c2.Stats.Interpolated || c1.Stats.Skipped != c2.Stats.Skipped {
		t.Fatalf("non-deterministic stats: %+v vs %+v", c1.Stats, c2.Stats)
	}
}
