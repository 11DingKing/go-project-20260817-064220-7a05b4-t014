// Package metric implements the pure numerical helpers used by the backtester:
// daily returns, sample standard deviation, period return, annualised
// volatility and maximum drawdown. All functions are deterministic and
// side-effect free.
package metric

import "math"

// Returns computes the simple daily return series r[i] = v[i]/v[i-1] - 1 for
// i = 1..len(v)-1. It returns nil for series shorter than two points. A zero or
// negative denominator yields a zero return for that step to avoid NaN/Inf.
func Returns(v []float64) []float64 {
	if len(v) < 2 {
		return nil
	}
	r := make([]float64, 0, len(v)-1)
	for i := 1; i < len(v); i++ {
		if v[i-1] <= 0 {
			r = append(r, 0)
			continue
		}
		r = append(r, v[i]/v[i-1]-1)
	}
	return r
}

// Mean returns the arithmetic mean, or 0 for an empty slice.
func Mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var s float64
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

// StdDev returns the sample standard deviation (n-1 denominator). It returns 0
// for fewer than two samples.
func StdDev(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	m := Mean(xs)
	var ss float64
	for _, x := range xs {
		d := x - m
		ss += d * d
	}
	return math.Sqrt(ss / float64(len(xs)-1))
}

// PeriodReturn is end/start - 1. It returns 0 when start is non-positive.
func PeriodReturn(start, end float64) float64 {
	if start <= 0 {
		return 0
	}
	return end/start - 1
}

// AnnualizedVolatility scales the standard deviation of daily returns by the
// square root of the number of trading days per year. daysPerYear must be >= 1.
func AnnualizedVolatility(dailyReturns []float64, daysPerYear int) float64 {
	if daysPerYear < 1 {
		daysPerYear = 1
	}
	return StdDev(dailyReturns) * math.Sqrt(float64(daysPerYear))
}
