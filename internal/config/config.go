// Package config defines the user-tunable parameters that drive cleaning and
// backtesting, loads them from a JSON file, and validates every field with a
// specific, locatable error message so the user can correct and re-run.
package config

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
)

// Purchase method identifiers.
const (
	MethodOneTime = "one_time" // invest the full principal at entry
	MethodDCA     = "dca"      // equal-amount regular investment across the hold
)

// Config holds all parameters. It is the single source of truth for both the
// cleaner and the backtester, which makes repeated runs fully reproducible.
type Config struct {
	ObservationWindow  int     `json:"observation_window"`
	HoldingPeriod      int     `json:"holding_period"`
	PurchaseMethod     string  `json:"purchase_method"`
	FeeRate            float64 `json:"fee_rate"`
	Principal          float64 `json:"principal"`
	TradingDaysPerYear int     `json:"trading_days_per_year"`
	JumpThreshold      float64 `json:"jump_threshold"`
	MaxGapDays         int     `json:"max_gap_days"`
}

// Validate checks all fields and returns the first violation with enough
// detail to identify the offending parameter and its allowed range.
func (c Config) Validate() error {
	switch {
	case c.ObservationWindow < 1:
		return fmt.Errorf("observation_window must be >= 1, got %d", c.ObservationWindow)
	case c.HoldingPeriod < 1:
		return fmt.Errorf("holding_period must be >= 1, got %d", c.HoldingPeriod)
	case c.HoldingPeriod > c.ObservationWindow:
		return fmt.Errorf("holding_period=%d must be <= observation_window=%d", c.HoldingPeriod, c.ObservationWindow)
	case c.PurchaseMethod != MethodOneTime && c.PurchaseMethod != MethodDCA:
		return fmt.Errorf("purchase_method must be %q or %q, got %q", MethodOneTime, MethodDCA, c.PurchaseMethod)
	case math.IsNaN(c.FeeRate) || math.IsInf(c.FeeRate, 0):
		return fmt.Errorf("fee_rate must be finite, got %v", c.FeeRate)
	case c.FeeRate < 0 || c.FeeRate >= 1:
		return fmt.Errorf("fee_rate must be in [0,1), got %v", c.FeeRate)
	case c.Principal <= 0:
		return fmt.Errorf("principal must be > 0, got %v", c.Principal)
	case c.TradingDaysPerYear < 1:
		return fmt.Errorf("trading_days_per_year must be >= 1, got %d", c.TradingDaysPerYear)
	case math.IsNaN(c.JumpThreshold) || math.IsInf(c.JumpThreshold, 0):
		return fmt.Errorf("jump_threshold must be finite, got %v", c.JumpThreshold)
	case c.JumpThreshold < 0:
		return fmt.Errorf("jump_threshold must be >= 0, got %v", c.JumpThreshold)
	case c.MaxGapDays < 0:
		return fmt.Errorf("max_gap_days must be >= 0, got %d", c.MaxGapDays)
	}
	return nil
}

// Parse decodes JSON from r and validates the result.
func Parse(r io.Reader) (Config, error) {
	var c Config
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// LoadFile reads and parses a config JSON file from disk.
func LoadFile(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config %q: %w", path, err)
	}
	defer f.Close()
	return Parse(f)
}

// Marshal returns a canonical JSON encoding of the config. Field order follows
// struct declaration order so the encoding is stable and suitable for hashing.
func (c Config) Marshal() ([]byte, error) {
	return json.Marshal(c)
}
