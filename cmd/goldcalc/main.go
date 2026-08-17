// Command goldcalc is a local, deterministic gold-investment backtesting tool
// for household asset allocation. It reads a daily gold-price CSV and a JSON
// config, cleans the series (abnormal-jump removal + gap interpolation), runs a
// per-window backtest under a one-time or dollar-cost-averaging plan, and emits
// a stable JSON report (with an optional human-readable summary on stderr).
//
// Identical inputs always produce byte-identical output, which makes the results
// suitable for review and historical re-verification.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/household/goldcalc/internal/backtest"
	"github.com/household/goldcalc/internal/clean"
	"github.com/household/goldcalc/internal/config"
	"github.com/household/goldcalc/internal/price"
	"github.com/household/goldcalc/internal/report"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintln(os.Stderr, "goldcalc:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("goldcalc", flag.ContinueOnError)
	dataPath := fs.String("data", "", "path to daily gold-price CSV (header: date,price)")
	configPath := fs.String("config", "", "path to JSON config file")
	outPath := fs.String("out", "", "write JSON report to this file (default: stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dataPath == "" || *configPath == "" {
		return errors.New("both -data and -config are required; use -data <prices.csv> -config <config.json>")
	}

	cfg, err := config.LoadFile(*configPath)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	dataBytes, err := os.ReadFile(*dataPath)
	if err != nil {
		return fmt.Errorf("read data: %w", err)
	}
	series, issues, err := price.ParseCSV(bytes.NewReader(dataBytes))
	if err != nil {
		return fmt.Errorf("parse data: %w", err)
	}
	for _, is := range issues {
		fmt.Fprintln(os.Stderr, "warning:", is)
	}

	cs, err := clean.Clean(series, clean.Params{JumpThreshold: cfg.JumpThreshold, MaxGapDays: cfg.MaxGapDays})
	if err != nil {
		return fmt.Errorf("clean: %w", err)
	}

	eng, err := backtest.New(cfg)
	if err != nil {
		return err
	}
	bt, err := eng.Run(context.Background(), cs)
	if err != nil {
		return fmt.Errorf("backtest: %w", err)
	}

	cfgBytes, err := cfg.Marshal()
	if err != nil {
		return err
	}
	seriesBytes, err := canonicalSeries(series)
	if err != nil {
		return err
	}
	doc, err := report.Build(cs, bt, cfgBytes, seriesBytes)
	if err != nil {
		return err
	}

	jsonBytes, err := report.Marshal(doc)
	if err != nil {
		return err
	}
	if *outPath == "" {
		if _, err := os.Stdout.Write(jsonBytes); err != nil {
			return err
		}
		fmt.Fprintln(os.Stdout)
	} else if err := os.WriteFile(*outPath, jsonBytes, 0o644); err != nil {
		return fmt.Errorf("write out: %w", err)
	}
	fmt.Fprint(os.Stderr, report.RenderText(doc))
	return nil
}

type seriesRepr struct {
	Date    string  `json:"date"`
	Price   float64 `json:"price"`
	Missing bool    `json:"missing"`
}

// canonicalSeries renders the parsed series as stable JSON so the input
// fingerprint reflects the semantic input (not source-file formatting). This is
// what guarantees that identical inputs yield identical fingerprints and output.
func canonicalSeries(s price.Series) ([]byte, error) {
	rep := make([]seriesRepr, s.Len())
	for i := 0; i < s.Len(); i++ {
		rep[i] = seriesRepr{Date: s.FormatDate(i), Price: s.Price(i), Missing: s.Missing(i)}
	}
	return json.Marshal(rep)
}
