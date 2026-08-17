// Package clean turns a raw price.Series into a CleanedSeries that the
// backtester can iterate without worrying about bad data. It performs two
// deterministic passes:
//
//  1. Abnormal-jump removal: a present observation whose single-day change
//     relative to the immediately preceding present observation exceeds the
//     configured threshold is flagged abnormal and treated as missing. A jump
//     spanning a pre-existing gap is never flagged, because the change is not a
//     single-day move.
//  2. Gap interpolation: maximal runs of consecutive missing observations are
//     filled by linear interpolation between the surrounding present values
//     when the run length is within MaxGapDays. Longer runs, and runs that
//     touch the series boundary (no before or after value), are marked Skipped
//     so the backtester can exclude windows overlapping them.
//
// Every decision is recorded in CleanStats so reports can explain exactly
// which observations changed and which were excluded.
package clean

import (
	"fmt"
	"math"
	"time"

	"github.com/household/goldcalc/internal/price"
)

// Params controls the cleaning behaviour.
type Params struct {
	// JumpThreshold is the maximum allowed absolute single-day relative change.
	// A value <= 0 disables abnormal-jump removal.
	JumpThreshold float64
	// MaxGapDays is the largest run of consecutive missing observations that
	// will be interpolated. Runs longer than this are marked Skipped.
	MaxGapDays int
}

// Validate ensures the parameters are within usable bounds.
func (p Params) Validate() error {
	if math.IsNaN(p.JumpThreshold) || math.IsInf(p.JumpThreshold, 0) {
		return fmt.Errorf("jump_threshold must be a finite number")
	}
	if p.JumpThreshold < 0 {
		return fmt.Errorf("jump_threshold must be >= 0, got %v", p.JumpThreshold)
	}
	if p.MaxGapDays < 0 {
		return fmt.Errorf("max_gap_days must be >= 0, got %d", p.MaxGapDays)
	}
	return nil
}

// CleanStats summarises the modifications applied during cleaning.
type CleanStats struct {
	Removed         int      // observations flagged abnormal
	RemovedAt       []int    // indices flagged abnormal
	Interpolated    int      // observations filled by interpolation
	InterpolatedAt  []int    // indices interpolated
	Skipped         int      // observations in excluded regions
	SkippedRanges   []Range  // contiguous skipped index ranges (inclusive)
	SkippedDateText []string // human-readable skipped date ranges
}

// Range is an inclusive [First, Last] index range.
type Range struct{ First, Last int }

func (r Range) String() string { return fmt.Sprintf("[%d,%d]", r.First, r.Last) }

// CleanedSeries is the output of Clean. Prices holds the valid or interpolated
// price for every index; for skipped indices the price is zero and the index is
// marked in both Missing and Skipped.
type CleanedSeries struct {
	Dates        []time.Time
	Prices       []float64
	Missing      []bool
	Skipped      []bool
	Interpolated []bool
	Stats        CleanStats
}

// Len returns the number of observations.
func (c CleanedSeries) Len() int { return len(c.Dates) }

// Date returns the date of the i-th observation.
func (c CleanedSeries) Date(i int) time.Time { return c.Dates[i] }

// Price returns the price of the i-th observation. For skipped indices the
// value is zero and SkippedAt returns true.
func (c CleanedSeries) Price(i int) float64 { return c.Prices[i] }

// SkippedAt reports whether the i-th observation is in an excluded region.
func (c CleanedSeries) SkippedAt(i int) bool { return c.Skipped[i] }

// InterpolatedAt reports whether the i-th observation was filled by the cleaner.
func (c CleanedSeries) InterpolatedAt(i int) bool { return c.Interpolated[i] }

// MissingAt reports whether the i-th observation has no usable price.
func (c CleanedSeries) MissingAt(i int) bool { return c.Missing[i] }

// Clean applies the configured cleaning passes to a raw series.
func Clean(s price.Series, p Params) (CleanedSeries, error) {
	if err := p.Validate(); err != nil {
		return CleanedSeries{}, err
	}
	n := s.Len()
	if n == 0 {
		return CleanedSeries{}, fmt.Errorf("cannot clean empty series")
	}
	dates := make([]time.Time, n)
	prices := make([]float64, n)
	missing := make([]bool, n)
	interpolated := make([]bool, n)
	for i := 0; i < n; i++ {
		dates[i] = s.Date(i)
		if s.Missing(i) {
			missing[i] = true
			continue
		}
		prices[i] = s.Price(i)
	}

	stats := CleanStats{}
	removeAbnormal(prices, missing, p.JumpThreshold, &stats)
	classifyGaps(prices, missing, interpolated, dates, p.MaxGapDays, &stats)

	return CleanedSeries{
		Dates:        dates,
		Prices:       prices,
		Missing:      missing,
		Skipped:      computeSkipped(missing, n),
		Interpolated: interpolated,
		Stats:        stats,
	}, nil
}

// removeAbnormal flags present observations whose single-day change relative to
// the immediately preceding present observation exceeds threshold. Changes
// spanning a gap are never flagged.
func removeAbnormal(prices []float64, missing []bool, threshold float64, stats *CleanStats) {
	if threshold <= 0 {
		return
	}
	lastValid := -1
	for i := 0; i < len(prices); i++ {
		if missing[i] {
			continue
		}
		if lastValid >= 0 && i == lastValid+1 {
			prev := prices[lastValid]
			if prev != 0 {
				change := math.Abs(prices[i]-prev) / math.Abs(prev)
				if change > threshold {
					missing[i] = true
					prices[i] = 0
					stats.Removed++
					stats.RemovedAt = append(stats.RemovedAt, i)
					continue
				}
			}
		}
		lastValid = i
	}
}

// classifyGaps walks maximal runs of consecutive missing observations and either
// linearly interpolates them (when bounded and within MaxGapDays) or marks them
// as skipped.
func classifyGaps(prices []float64, missing, interpolated []bool, dates []time.Time, maxGap int, stats *CleanStats) {
	n := len(prices)
	i := 0
	for i < n {
		if !missing[i] {
			i++
			continue
		}
		j := i
		for j+1 < n && missing[j+1] {
			j++
		}
		handleGap(prices, missing, interpolated, dates, i, j, maxGap, stats)
		i = j + 1
	}
}

func handleGap(prices []float64, missing, interpolated []bool, dates []time.Time, first, last, maxGap int, stats *CleanStats) {
	before := first - 1
	after := last + 1
	gapLen := last - first + 1

	if before < 0 || after >= len(prices) || gapLen > maxGap {
		stats.SkippedRanges = append(stats.SkippedRanges, Range{First: first, Last: last})
		stats.SkippedDateText = append(stats.SkippedDateText,
			fmt.Sprintf("[%s, %s] (%d day(s))", dates[first].Format(price.DateFormat), dates[last].Format(price.DateFormat), gapLen))
		stats.Skipped += gapLen
		return
	}

	a := prices[before]
	b := prices[after]
	for k := 0; k < gapLen; k++ {
		t := float64(k+1) / float64(gapLen+1)
		idx := first + k
		prices[idx] = a + (b-a)*t
		missing[idx] = false
		interpolated[idx] = true
		stats.Interpolated++
		stats.InterpolatedAt = append(stats.InterpolatedAt, idx)
	}
}

// computeSkipped returns a mask that is true for every index covered by a
// skipped range. Indices that remain missing (only possible within skipped
// ranges after classifyGaps) are also considered skipped.
func computeSkipped(missing []bool, n int) []bool {
	sk := make([]bool, n)
	for i := 0; i < n; i++ {
		if missing[i] {
			sk[i] = true
		}
	}
	return sk
}
