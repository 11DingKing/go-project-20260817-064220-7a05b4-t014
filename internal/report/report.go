// Package report assembles the final, auditable output document. The document
// is fully deterministic: it contains no wall-clock timestamps, only data- and
// config-derived content, so two runs with identical inputs produce byte-for-
// byte identical JSON. It carries an input fingerprint (proving which data and
// config were used) and a result hash (proving the computed results match),
// both of which make historical review and re-verification straightforward.
package report

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/household/goldcalc/internal/backtest"
	"github.com/household/goldcalc/internal/clean"
	"github.com/household/goldcalc/internal/price"
)

const (
	toolName      = "goldcalc"
	schemaVersion = 1
)

// CleanSummary mirrors the cleaner statistics for the document.
type CleanSummary struct {
	Observations   int      `json:"observations"`
	Removed        int      `json:"removed"`
	RemovedAt      []int    `json:"removed_at,omitempty"`
	Interpolated   int      `json:"interpolated"`
	InterpolatedAt []int    `json:"interpolated_at,omitempty"`
	Skipped        int      `json:"skipped"`
	SkippedRanges  []string `json:"skipped_ranges,omitempty"`
}

// SeriesRange describes the cleaned series span.
type SeriesRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Count int    `json:"count"`
}

// Document is the complete, deterministic output of one run.
type Document struct {
	Tool             string          `json:"tool"`
	SchemaVersion    int             `json:"schema_version"`
	InputFingerprint string          `json:"input_fingerprint"`
	ResultHash       string          `json:"result_hash"`
	SeriesRange      SeriesRange     `json:"series_range"`
	Cleaning         CleanSummary    `json:"cleaning"`
	Backtest         backtest.Report `json:"backtest"`
}

// Build constructs a Document from the cleaned series, backtest report, the
// canonical config bytes and the raw input data bytes. The fingerprints make
// the result independently verifiable.
func Build(cs clean.CleanedSeries, bt backtest.Report, cfgBytes, dataBytes []byte) (Document, error) {
	h := sha256.New()
	h.Write(cfgBytes)
	h.Write(dataBytes)
	fingerprint := hex.EncodeToString(h.Sum(nil))

	btBytes, err := json.Marshal(bt)
	if err != nil {
		return Document{}, fmt.Errorf("marshal backtest report: %w", err)
	}
	h2 := sha256.Sum256(btBytes)
	resultHash := hex.EncodeToString(h2[:])

	doc := Document{
		Tool:             toolName,
		SchemaVersion:    schemaVersion,
		InputFingerprint: fingerprint,
		ResultHash:       resultHash,
		SeriesRange:      seriesRange(cs),
		Cleaning:         cleanSummary(cs),
		Backtest:         bt,
	}
	return doc, nil
}

func seriesRange(cs clean.CleanedSeries) SeriesRange {
	if cs.Len() == 0 {
		return SeriesRange{}
	}
	return SeriesRange{
		Start: cs.Date(0).Format(price.DateFormat),
		End:   cs.Date(cs.Len() - 1).Format(price.DateFormat),
		Count: cs.Len(),
	}
}

func cleanSummary(cs clean.CleanedSeries) CleanSummary {
	st := cs.Stats
	return CleanSummary{
		Observations:   cs.Len(),
		Removed:        st.Removed,
		RemovedAt:      st.RemovedAt,
		Interpolated:   st.Interpolated,
		InterpolatedAt: st.InterpolatedAt,
		Skipped:        st.Skipped,
		SkippedRanges:  st.SkippedDateText,
	}
}

// Marshal encodes the document as indented JSON. Because the document contains
// only deterministic content, the encoding is stable across repeated runs.
func Marshal(d Document) ([]byte, error) {
	return json.MarshalIndent(d, "", "  ")
}

// RenderText produces a concise human-readable summary of the document.
func RenderText(d Document) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s schema v%d\n", d.Tool, d.SchemaVersion)
	fmt.Fprintf(&b, "series: %s -> %s (%d observations)\n", d.SeriesRange.Start, d.SeriesRange.End, d.SeriesRange.Count)
	fmt.Fprintf(&b, "cleaning: removed=%d interpolated=%d skipped=%d\n", d.Cleaning.Removed, d.Cleaning.Interpolated, d.Cleaning.Skipped)
	for _, r := range d.Cleaning.SkippedRanges {
		fmt.Fprintf(&b, "  skipped gap: %s\n", r)
	}
	s := d.Backtest.Summary
	fmt.Fprintf(&b, "backtest: total=%d computed=%d skipped=%d insufficient=%d cancelled=%t\n",
		s.Total, s.Computed, s.Skipped, s.Insufficient, s.Cancelled)
	if s.Computed > 0 {
		fmt.Fprintf(&b, "avg over computed windows: return=%.4f max_drawdown=%.4f annualized_volatility=%.4f\n",
			s.AvgReturn, s.AvgMaxDD, s.AvgVol)
	}
	fmt.Fprintf(&b, "input_fingerprint=%s\n", d.InputFingerprint)
	fmt.Fprintf(&b, "result_hash=%s\n", d.ResultHash)
	for _, w := range d.Backtest.Windows {
		switch w.Status {
		case backtest.StatusComputed:
			fmt.Fprintf(&b, "  window %d [%s..%s] computed: return=%.4f max_dd=%.4f vol=%.4f nav_points=%d\n",
				w.WindowIndex, w.StartDate, w.EndDate, w.PeriodReturn, w.MaxDrawdown, w.AnnualizedVol, len(w.NetValue))
		default:
			fmt.Fprintf(&b, "  window %d [%s..%s] %s: %s\n",
				w.WindowIndex, w.StartDate, w.EndDate, w.Status, w.Reason)
		}
	}
	return b.String()
}
