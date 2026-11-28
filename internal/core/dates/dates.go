// SPDX-License-Identifier: MIT

// Package dates keeps the precision of a date as recorded by the breeder.
//
// A birth date may be known to the day, to the month, to the year or not at
// all. Storing nulls alone would lose that distinction, so every date column
// is paired with a Precision value.
package dates

import (
	"fmt"
	"strings"
	"time"
)

// Precision tells how much of a date is known.
type Precision int

const (
	// Unknown means the date was not recorded.
	Unknown Precision = iota
	// YearOnly means only the year is known.
	YearOnly
	// MonthOnly means the year and month are known.
	MonthOnly
	// Day means the full date is known.
	Day
)

// String renders the precision for logs and tests.
func (p Precision) String() string {
	switch p {
	case YearOnly:
		return "ano"
	case MonthOnly:
		return "mes"
	case Day:
		return "dia"
	default:
		return "desconhecida"
	}
}

// Parse reads a date written in ISO order and reports its precision.
//
// Accepted: "2024", "2024-05", "2024-05-12" and "2024-05-12T10:00:00Z".
func Parse(s string) (time.Time, Precision, error) {
	s = strings.TrimSpace(s)
	switch len(s) {
	case 4:
		t, err := time.Parse("2006", s)
		return t, YearOnly, err
	case 7:
		t, err := time.Parse("2006-01", s)
		return t, MonthOnly, err
	case 10:
		t, err := time.Parse("2006-01-02", s)
		return t, Day, err
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, Unknown, fmt.Errorf("dates: cannot parse %q: %w", s, err)
	}
	return t, Day, nil
}

// Format renders a date using the precision it was recorded with.
func Format(t time.Time, p Precision) string {
	switch p {
	case YearOnly:
		return t.Format("2006")
	case MonthOnly:
		return t.Format("01/2006")
	case Day:
		return t.Format("02/01/2006")
	default:
		return ""
	}
}
