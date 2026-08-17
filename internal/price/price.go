// Package price parses and represents the raw daily gold-price series that the
// tool consumes. Parsing is strict about structure (header and duplicate dates)
// but tolerant of per-row data problems: malformed rows are reported with their
// line and column so the user can fix the source file and re-run, while empty
// price fields are kept as explicitly missing observations for the cleaner.
package price

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DateFormat is the strict date layout expected in the CSV input.
const DateFormat = "2006-01-02"

// Point is a single daily gold-price observation. A point whose price is not
// available in the source (or has been invalidated by the cleaner) has Missing
// set to true; Price is then undefined and must not be used directly.
type Point struct {
	Date    time.Time
	Price   float64
	Missing bool
}

// Series is an ordered collection of daily Points sorted strictly ascending by
// Date with no duplicates.
type Series struct {
	Points []Point
}

// ParseIssue describes a non-fatal problem found in a single CSV record.
type ParseIssue struct {
	Line   int
	Column string
	Value  string
	Err    string
}

// String renders a ParseIssue with enough detail to locate the offending cell.
func (p ParseIssue) String() string {
	return fmt.Sprintf("line %d column %q: %s (value=%q)", p.Line, p.Column, p.Err, p.Value)
}

type columnMap struct{ date, price int }

func mapColumns(header []string) (columnMap, error) {
	cm := columnMap{date: -1, price: -1}
	for i, h := range header {
		switch strings.ToLower(strings.TrimSpace(h)) {
		case "date":
			cm.date = i
		case "price":
			cm.price = i
		}
	}
	if cm.date < 0 || cm.price < 0 {
		return cm, fmt.Errorf("header must contain date and price columns, got %v", header)
	}
	return cm, nil
}

// ParseCSV reads a CSV stream whose header contains date and price columns. It
// returns the parsed Series, any non-fatal per-row issues, and a fatal error
// for structural problems (bad header, duplicate dates, no valid rows). Empty
// price cells become Missing points; malformed rows are skipped and reported.
func ParseCSV(r io.Reader) (Series, []ParseIssue, error) {
	rd := csv.NewReader(bufio.NewReader(r))
	rd.FieldsPerRecord = -1
	rd.TrimLeadingSpace = true
	rd.ReuseRecord = true

	header, err := rd.Read()
	if err != nil {
		return Series{}, nil, fmt.Errorf("read header: %w", err)
	}
	cols, err := mapColumns(header)
	if err != nil {
		return Series{}, nil, err
	}

	var pts []Point
	var issues []ParseIssue
	line := 1 // header occupies line 1

	for {
		rec, rerr := rd.Read()
		line++
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			issues = append(issues, ParseIssue{Line: line, Column: "row", Err: rerr.Error()})
			continue
		}
		if len(rec) <= cols.date || len(rec) <= cols.price {
			issues = append(issues, ParseIssue{Line: line, Column: "row", Err: "insufficient columns"})
			continue
		}
		dateStr := strings.TrimSpace(rec[cols.date])
		priceStr := strings.TrimSpace(rec[cols.price])

		dt, derr := time.Parse(DateFormat, dateStr)
		if derr != nil {
			issues = append(issues, ParseIssue{Line: line, Column: "date", Value: dateStr, Err: "invalid date, expected YYYY-MM-DD"})
			continue
		}

		pt := Point{Date: dt}
		switch {
		case priceStr == "":
			pt.Missing = true
		default:
			v, perr := strconv.ParseFloat(priceStr, 64)
			if perr != nil {
				issues = append(issues, ParseIssue{Line: line, Column: "price", Value: priceStr, Err: "invalid number"})
				continue
			}
			pt.Price = v
		}
		pts = append(pts, pt)
	}

	if len(pts) == 0 {
		first := "none"
		if len(issues) > 0 {
			first = issues[0].String()
		}
		return Series{}, issues, fmt.Errorf("no valid data rows parsed; %d row(s) had issues (first: %s)", len(issues), first)
	}

	sort.SliceStable(pts, func(i, j int) bool {
		return pts[i].Date.Before(pts[j].Date)
	})

	if dup := firstDuplicate(pts); dup != "" {
		return Series{}, issues, fmt.Errorf("duplicate date %s detected; remove duplicates and re-run", dup)
	}

	return Series{Points: pts}, issues, nil
}

func firstDuplicate(pts []Point) string {
	for i := 1; i < len(pts); i++ {
		if pts[i].Date.Equal(pts[i-1].Date) {
			return pts[i].Date.Format(DateFormat)
		}
	}
	return ""
}
