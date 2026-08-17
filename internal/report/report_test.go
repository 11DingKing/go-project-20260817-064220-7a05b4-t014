package report

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/household/goldcalc/internal/backtest"
	"github.com/household/goldcalc/internal/clean"
	"github.com/household/goldcalc/internal/config"
	"github.com/household/goldcalc/internal/price"
)

func mkCleaned(prices []float64) clean.CleanedSeries {
	n := len(prices)
	dates := make([]time.Time, n)
	for i := range dates {
		dates[i] = time.Date(2024, 1, 2+i, 0, 0, 0, 0, time.UTC)
	}
	return clean.CleanedSeries{Dates: dates, Prices: prices, Missing: make([]bool, n), Skipped: make([]bool, n), Interpolated: make([]bool, n)}
}

func sampleDoc(t *testing.T) Document {
	t.Helper()
	cfg := config.Config{ObservationWindow: 3, HoldingPeriod: 3, PurchaseMethod: config.MethodOneTime,
		FeeRate: 0, Principal: 100, TradingDaysPerYear: 252, JumpThreshold: 0.2, MaxGapDays: 3}
	eng, err := backtest.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	cs := mkCleaned([]float64{100, 110, 120, 130, 125, 140, 130, 150, 160, 170})
	bt, err := eng.Run(t.Context(), cs)
	if err != nil {
		t.Fatal(err)
	}
	cfgBytes, _ := cfg.Marshal()
	doc, err := Build(cs, bt, cfgBytes, []byte("date,price\n...raw bytes..."))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestBuildDeterministicAndHashesPresent(t *testing.T) {
	d1 := sampleDoc(t)
	d2 := sampleDoc(t)
	if d1.InputFingerprint != d2.InputFingerprint {
		t.Fatal("input fingerprint not stable")
	}
	if d1.ResultHash != d2.ResultHash {
		t.Fatal("result hash not stable")
	}
	if d1.InputFingerprint == "" || d1.ResultHash == "" {
		t.Fatal("hashes empty")
	}
	if d1.InputFingerprint == d1.ResultHash {
		t.Fatal("fingerprints should differ")
	}
}

func TestMarshalStableBytes(t *testing.T) {
	d := sampleDoc(t)
	b1, err := Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := Marshal(sampleDoc(t))
	if string(b1) != string(b2) {
		t.Fatal("marshaled document is not byte-stable")
	}
	if !strings.Contains(string(b1), `"input_fingerprint"`) || !strings.Contains(string(b1), `"result_hash"`) {
		t.Fatal("document missing required fields")
	}
}

func TestMarshalRoundtrip(t *testing.T) {
	d := sampleDoc(t)
	b, _ := Marshal(d)
	var back Document
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.InputFingerprint != d.InputFingerprint || back.ResultHash != d.ResultHash {
		t.Fatal("roundtrip lost hashes")
	}
	if back.SeriesRange.Count != d.SeriesRange.Count {
		t.Fatal("roundtrip lost series count")
	}
}

func TestRenderTextIncludesSkippedAndComputed(t *testing.T) {
	cfg := config.Config{ObservationWindow: 3, HoldingPeriod: 3, PurchaseMethod: config.MethodOneTime,
		FeeRate: 0, Principal: 100, TradingDaysPerYear: 252, JumpThreshold: 0.2, MaxGapDays: 3}
	eng, _ := backtest.New(cfg)
	cs := mkCleaned([]float64{100, 110, 120, 130, 140, 150})
	cs.Skipped[1] = true
	bt, _ := eng.Run(t.Context(), cs)
	cfgBytes, _ := cfg.Marshal()
	doc, _ := Build(cs, bt, cfgBytes, []byte("raw"))
	txt := RenderText(doc)
	if !strings.Contains(txt, "skipped=1") {
		t.Fatalf("text missing skipped count: %s", txt)
	}
	if !strings.Contains(txt, "window 0") {
		t.Fatalf("text missing window detail: %s", txt)
	}
	if !strings.Contains(txt, "result_hash=") {
		t.Fatalf("text missing result hash: %s", txt)
	}
}

func TestCleaningSummaryCarriesSkippedRanges(t *testing.T) {
	pts := []price.Point{
		{Date: time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC), Price: 100},
		{Date: time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC), Missing: true},
		{Date: time.Date(2024, 1, 4, 0, 0, 0, 0, time.UTC), Missing: true},
		{Date: time.Date(2024, 1, 5, 0, 0, 0, 0, time.UTC), Missing: true},
		{Date: time.Date(2024, 1, 6, 0, 0, 0, 0, time.UTC), Missing: true},
		{Date: time.Date(2024, 1, 7, 0, 0, 0, 0, time.UTC), Price: 120},
	}
	cs, err := clean.Clean(price.Series{Points: pts}, clean.Params{JumpThreshold: 0.2, MaxGapDays: 3})
	if err != nil {
		t.Fatal(err)
	}
	sum := cleanSummary(cs)
	if sum.Skipped != 4 || len(sum.SkippedRanges) != 1 {
		t.Fatalf("clean summary wrong: %+v", sum)
	}
}
