package price

import (
	"fmt"
	"sort"
	"time"
)

// Len returns the number of observations in the series.
func (s Series) Len() int { return len(s.Points) }

// Date returns the date of the i-th observation.
func (s Series) Date(i int) time.Time { return s.Points[i].Date }

// Price returns the price of the i-th observation. Callers must check Missing
// first; the value for a missing point is undefined.
func (s Series) Price(i int) float64 { return s.Points[i].Price }

// Missing reports whether the i-th observation has no usable price.
func (s Series) Missing(i int) bool { return s.Points[i].Missing }

// FormatDate formats the i-th observation's date as YYYY-MM-DD.
func (s Series) FormatDate(i int) string { return s.Points[i].Date.Format(DateFormat) }

// First returns the earliest point and true, or false for an empty series.
func (s Series) First() (Point, bool) {
	if len(s.Points) == 0 {
		return Point{}, false
	}
	return s.Points[0], true
}

// Last returns the latest point and true, or false for an empty series.
func (s Series) Last() (Point, bool) {
	if len(s.Points) == 0 {
		return Point{}, false
	}
	return s.Points[len(s.Points)-1], true
}

// IndexOf returns the index of the point whose date equals d, or -1 if absent.
// The series is sorted ascending so a binary search is used.
func (s Series) IndexOf(d time.Time) int {
	idx := sort.Search(len(s.Points), func(i int) bool {
		return !s.Points[i].Date.Before(d)
	})
	if idx < len(s.Points) && s.Points[idx].Date.Equal(d) {
		return idx
	}
	return -1
}

// FormatRange renders a human-readable [start, end] date range for reports.
func (s Series) FormatRange(i, j int) string {
	if i < 0 || j < 0 || i >= s.Len() || j >= s.Len() || i > j {
		return "[invalid range]"
	}
	return fmt.Sprintf("[%s, %s]", s.FormatDate(i), s.FormatDate(j))
}

// MissingCount counts how many observations are flagged missing.
func (s Series) MissingCount() int {
	n := 0
	for _, p := range s.Points {
		if p.Missing {
			n++
		}
	}
	return n
}
