package config

import (
	"strings"
	"testing"
)

func validJSON() string {
	return `{
		"observation_window": 30,
		"holding_period": 20,
		"purchase_method": "dca",
		"fee_rate": 0.001,
		"principal": 100000,
		"trading_days_per_year": 252,
		"jump_threshold": 0.2,
		"max_gap_days": 3
	}`
}

func TestParseValid(t *testing.T) {
	c, err := Parse(strings.NewReader(validJSON()))
	if err != nil {
		t.Fatal(err)
	}
	if c.ObservationWindow != 30 || c.HoldingPeriod != 20 || c.PurchaseMethod != MethodDCA {
		t.Fatalf("unexpected config: %+v", c)
	}
	if c.FeeRate != 0.001 {
		t.Fatalf("fee rate wrong: %v", c.FeeRate)
	}
}

func TestParseHoldingExceedsWindow(t *testing.T) {
	j := strings.Replace(validJSON(), `"holding_period": 20`, `"holding_period": 40`, 1)
	_, err := Parse(strings.NewReader(j))
	if err == nil || !strings.Contains(err.Error(), "holding_period=40") || !strings.Contains(err.Error(), "observation_window=30") {
		t.Fatalf("expected specific holding>window error, got %v", err)
	}
}

func TestParseBadMethod(t *testing.T) {
	j := strings.Replace(validJSON(), `"dca"`, `"lump"`, 1)
	_, err := Parse(strings.NewReader(j))
	if err == nil || !strings.Contains(err.Error(), "purchase_method") {
		t.Fatalf("expected purchase_method error, got %v", err)
	}
}

func TestParseFeeOutOfRange(t *testing.T) {
	for _, bad := range []string{`"fee_rate": -0.01`, `"fee_rate": 1`} {
		j := strings.Replace(validJSON(), `"fee_rate": 0.001`, bad, 1)
		if _, err := Parse(strings.NewReader(j)); err == nil {
			t.Fatalf("expected error for %s", bad)
		}
	}
}

func TestParseUnknownFieldRejected(t *testing.T) {
	j := strings.Replace(validJSON(), `"max_gap_days": 3`, `"max_gap_days": 3, "extra": 1`, 1)
	_, err := Parse(strings.NewReader(j))
	if err == nil || !strings.Contains(err.Error(), "extra") {
		t.Fatalf("expected unknown field error, got %v", err)
	}
}

func TestMarshalStable(t *testing.T) {
	c, _ := Parse(strings.NewReader(validJSON()))
	b1, _ := c.Marshal()
	b2, _ := c.Marshal()
	if string(b1) != string(b2) {
		t.Fatal("marshal not stable")
	}
}
