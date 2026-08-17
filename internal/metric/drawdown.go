package metric

// MaxDrawdown returns the largest peak-to-trough decline of a value series as a
// non-negative fraction (0.25 means a 25% drawdown). It returns 0 for series
// with fewer than two points or when no positive peak exists.
func MaxDrawdown(values []float64) float64 {
	if len(values) < 2 {
		return 0
	}
	var peak float64
	var maxDD float64
	for _, v := range values {
		if v > peak {
			peak = v
		}
		if peak > 0 {
			dd := (peak - v) / peak
			if dd > maxDD {
				maxDD = dd
			}
		}
	}
	return maxDD
}

// DrawdownSeries returns the running drawdown fraction at each point, relative
// to the running peak. The result has the same length as the input.
func DrawdownSeries(values []float64) []float64 {
	out := make([]float64, len(values))
	var peak float64
	for i, v := range values {
		if v > peak {
			peak = v
		}
		if peak > 0 {
			out[i] = (peak - v) / peak
		}
	}
	return out
}
