package price

import (
	"strings"
	"testing"
	"time"
)

func TestParseCSVValidWithMissingAndIssues(t *testing.T) {
	in := "date,price\n" +
		"2024-01-02,200.5\n" +
		"2024-01-03,\n" + // missing price
		"2024-01-04,201.0\n" +
		"2024-01-05,notanumber\n" + // bad price -> issue, skipped
		"2024-01-06,202.0\n"
	s, issues, err := ParseCSV(strings.NewReader(in))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if s.Len() != 4 {
		t.Fatalf("expected 4 points, got %d", s.Len())
	}
	if !s.Missing(1) {
		t.Fatalf("expected point 1 missing")
	}
	if len(issues) != 1 || issues[0].Column != "price" {
		t.Fatalf("expected 1 price issue, got %+v", issues)
	}
	if s.FormatDate(0) != "2024-01-02" {
		t.Fatalf("unexpected first date %s", s.FormatDate(0))
	}
}

func TestParseCSVDuplicateDatesFatal(t *testing.T) {
	in := "date,price\n2024-01-02,100\n2024-01-02,101\n"
	_, _, err := ParseCSV(strings.NewReader(in))
	if err == nil || !strings.Contains(err.Error(), "duplicate date 2024-01-02") {
		t.Fatalf("expected duplicate date error, got %v", err)
	}
}

func TestParseCSVBadHeaderFatal(t *testing.T) {
	in := "when,close\n2024-01-02,100\n"
	_, _, err := ParseCSV(strings.NewReader(in))
	if err == nil || !strings.Contains(err.Error(), "header") {
		t.Fatalf("expected header error, got %v", err)
	}
}

func TestParseCSVNoDataRowsFatal(t *testing.T) {
	_, _, err := ParseCSV(strings.NewReader("date,price\n"))
	if err == nil || !strings.Contains(err.Error(), "no valid data rows") {
		t.Fatalf("expected no-data error, got %v", err)
	}
}

func TestSeriesIndexOfAndRange(t *testing.T) {
	in := "date,price\n2024-01-02,1\n2024-01-03,2\n2024-01-05,3\n"
	s, _, err := ParseCSV(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	d := time.Date(2024, 1, 5, 0, 0, 0, 0, time.UTC)
	if s.IndexOf(d) != 2 {
		t.Fatalf("IndexOf = %d, want 2", s.IndexOf(d))
	}
	if s.IndexOf(time.Date(2024, 1, 4, 0, 0, 0, 0, time.UTC)) != -1 {
		t.Fatalf("IndexOf absent should be -1")
	}
	if got := s.FormatRange(0, 2); got != "[2024-01-02, 2024-01-05]" {
		t.Fatalf("FormatRange = %s", got)
	}
}
