// Package backtest drives the end-to-end simulation. It walks the cleaned
// series in non-overlapping observation windows and, for each window that is
// free of skipped data, simulates a hold of HoldingPeriod trading days under
// either a one-time purchase or an equal-amount dollar-cost-averaging plan,
// producing the period return, maximum drawdown, annualised volatility and the
// daily net-value curve. Windows that overlap a skipped gap or that do not
// contain enough data are reported explicitly so the user knows they did not
// participate. The engine respects a context for cancellation.
package backtest

import (
	"context"
	"fmt"
	"math"

	"github.com/household/goldcalc/internal/clean"
	"github.com/household/goldcalc/internal/config"
	"github.com/household/goldcalc/internal/metric"
	"github.com/household/goldcalc/internal/price"
)

// Window status values.
const (
	StatusComputed     = "computed"
	StatusSkipped      = "skipped"      // overlaps a skipped missing-data gap
	StatusInsufficient = "insufficient" // window does not contain a full hold
)

// NetPoint is one point on the daily net-value (NAV) curve, normalised so the
// entry principal is 1.0.
type NetPoint struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
}

// Result is the outcome for a single observation window.
type Result struct {
	WindowIndex   int        `json:"window_index"`
	StartDate     string     `json:"start_date"`
	EndDate       string     `json:"end_date"`
	Status        string     `json:"status"`
	Reason        string     `json:"reason,omitempty"`
	EntryIndex    int        `json:"entry_index"`
	ExitIndex     int        `json:"exit_index"`
	PeriodReturn  float64    `json:"period_return"`
	MaxDrawdown   float64    `json:"max_drawdown"`
	AnnualizedVol float64    `json:"annualized_volatility"`
	NetValue      []NetPoint `json:"net_value,omitempty"`
}

// Summary aggregates across all windows.
type Summary struct {
	Total        int     `json:"total"`
	Computed     int     `json:"computed"`
	Skipped      int     `json:"skipped"`
	Insufficient int     `json:"insufficient"`
	AvgReturn    float64 `json:"avg_return"`
	AvgMaxDD     float64 `json:"avg_max_drawdown"`
	AvgVol       float64 `json:"avg_volatility"`
	Cancelled    bool    `json:"cancelled"`
}

// Report is the full backtest output.
type Report struct {
	Windows []Result `json:"windows"`
	Summary Summary  `json:"summary"`
}

// Engine runs backtests for a fixed configuration.
type Engine struct {
	cfg config.Config
}

// New validates the configuration and returns an Engine.
func New(cfg config.Config) (*Engine, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("backtest config: %w", err)
	}
	return &Engine{cfg: cfg}, nil
}

// Config returns the engine's configuration.
func (e *Engine) Config() config.Config { return e.cfg }

// Run executes the backtest over a cleaned series. It is deterministic: the
// same series and configuration always yield the same Report. If ctx is
// cancelled, Run returns the partial report computed so far with
// Summary.Cancelled set.
func (e *Engine) Run(ctx context.Context, cs clean.CleanedSeries) (Report, error) {
	n := cs.Len()
	if n == 0 {
		return Report{}, fmt.Errorf("backtest over empty series")
	}
	W := e.cfg.ObservationWindow
	H := e.cfg.HoldingPeriod

	rep := Report{Windows: []Result{}}
	var sumReturn, sumDD, sumVol float64

	for k := 0; ; k++ {
		select {
		case <-ctx.Done():
			rep.Summary.Cancelled = true
			return e.finalize(rep, sumReturn, sumDD, sumVol), nil
		default:
		}

		entry := k * W
		if entry >= n {
			break
		}
		exit := entry + H
		if exit > n-1 {
			// remaining data cannot host a full hold
			rep.Windows = append(rep.Windows, Result{
				WindowIndex: k,
				StartDate:   cs.Date(entry).Format(price.DateFormat),
				EndDate:     cs.Date(n - 1).Format(price.DateFormat),
				Status:      StatusInsufficient,
				Reason:      fmt.Sprintf("only %d day(s) available, need %d", n-entry, H+1),
				EntryIndex:  entry,
				ExitIndex:   n - 1,
			})
			break
		}

		if reason, ok := e.skippedReason(cs, entry, exit); ok {
			rep.Windows = append(rep.Windows, Result{
				WindowIndex: k,
				StartDate:   cs.Date(entry).Format(price.DateFormat),
				EndDate:     cs.Date(exit).Format(price.DateFormat),
				Status:      StatusSkipped,
				Reason:      reason,
				EntryIndex:  entry,
				ExitIndex:   exit,
			})
			continue
		}

		prices := slicePrices(cs, entry, exit)
		nv := e.netValue(prices)
		rets := metric.Returns(nv)
		res := Result{
			WindowIndex:   k,
			StartDate:     cs.Date(entry).Format(price.DateFormat),
			EndDate:       cs.Date(exit).Format(price.DateFormat),
			Status:        StatusComputed,
			EntryIndex:    entry,
			ExitIndex:     exit,
			PeriodReturn:  nv[len(nv)-1] - 1,
			MaxDrawdown:   metric.MaxDrawdown(nv),
			AnnualizedVol: metric.AnnualizedVolatility(rets, e.cfg.TradingDaysPerYear),
			NetValue:      toNetPoints(cs, entry, exit, nv),
		}
		rep.Windows = append(rep.Windows, res)
		sumReturn += res.PeriodReturn
		sumDD += res.MaxDrawdown
		sumVol += res.AnnualizedVol
	}

	return e.finalize(rep, sumReturn, sumDD, sumVol), nil
}

// skippedReason returns a human-readable reason and true if any index in
// [entry, exit] lies in a skipped region.
func (e *Engine) skippedReason(cs clean.CleanedSeries, entry, exit int) (string, bool) {
	first := -1
	last := -1
	for idx := entry; idx <= exit; idx++ {
		if cs.SkippedAt(idx) {
			if first == -1 {
				first = idx
			}
			last = idx
		}
	}
	if first == -1 {
		return "", false
	}
	return fmt.Sprintf("overlaps missing-data gap [%s, %s]",
		cs.Date(first).Format(price.DateFormat), cs.Date(last).Format(price.DateFormat)), true
}

func slicePrices(cs clean.CleanedSeries, entry, exit int) []float64 {
	out := make([]float64, 0, exit-entry+1)
	for i := entry; i <= exit; i++ {
		out = append(out, cs.Price(i))
	}
	return out
}

func toNetPoints(cs clean.CleanedSeries, entry, exit int, nv []float64) []NetPoint {
	pts := make([]NetPoint, 0, len(nv))
	for i, v := range nv {
		pts = append(pts, NetPoint{Date: cs.Date(entry + i).Format(price.DateFormat), Value: v})
	}
	return pts
}

// netValue builds the normalised NAV curve for the holding period under the
// configured purchase method. nv[t] = accountValue[t] / principal.
func (e *Engine) netValue(prices []float64) []float64 {
	P := e.cfg.Principal
	f := e.cfg.FeeRate
	H := e.cfg.HoldingPeriod
	nv := make([]float64, H+1)

	switch e.cfg.PurchaseMethod {
	case config.MethodOneTime:
		shares := P * (1 - f) / prices[0]
		for t := 0; t < H; t++ {
			nv[t] = shares * prices[t] / P
		}
		nv[H] = shares * prices[H] * (1 - f) / P
	default: // config.MethodDCA
		install := P / float64(H)
		shares := make([]float64, H)
		for k := 0; k < H; k++ {
			shares[k] = install * (1 - f) / prices[k]
		}
		cum := 0.0
		for t := 0; t < H; t++ {
			cum += shares[t]
			cash := P - float64(t+1)*install
			nv[t] = (cum*prices[t] + cash) / P
		}
		nv[H] = cum * prices[H] * (1 - f) / P
	}
	return nv
}

func (e *Engine) finalize(rep Report, sumReturn, sumDD, sumVol float64) Report {
	cancelled := rep.Summary.Cancelled
	s := Summary{Total: len(rep.Windows), Cancelled: cancelled}
	for _, w := range rep.Windows {
		switch w.Status {
		case StatusComputed:
			s.Computed++
		case StatusSkipped:
			s.Skipped++
		case StatusInsufficient:
			s.Insufficient++
		}
	}
	if s.Computed > 0 {
		s.AvgReturn = sumReturn / float64(s.Computed)
		s.AvgMaxDD = sumDD / float64(s.Computed)
		s.AvgVol = sumVol / float64(s.Computed)
	}
	s.AvgReturn = normalizeZero(s.AvgReturn)
	s.AvgMaxDD = normalizeZero(s.AvgMaxDD)
	s.AvgVol = normalizeZero(s.AvgVol)
	rep.Summary = s
	return rep
}

func normalizeZero(v float64) float64 {
	if v == 0 || math.IsNaN(v) {
		return 0
	}
	return v
}
