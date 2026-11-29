// SPDX-License-Identifier: MIT

package doc

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// RaceReportRow is one classified bird. Qualified mirrors the classification
// rule selected by the caller; it never changes the order of the ranks.
type RaceReportRow struct {
	Position  int
	Ring      string
	Speed     float64
	Unit      string
	Digits    int
	FlightS   int
	Qualified bool
}

// RaceReportLabels carries already translated text. The document engine does
// not choose language: the interface supplies every visible string.
type RaceReportLabels struct {
	Title        string
	Race         string
	Organisation string
	Distance     string
	DistanceUnit string
	Date         string
	Position     string
	Ring         string
	Speed        string
	Flight       string
	FlightUnit   string
	Qualified    string
	Yes          string
	Arrived      string
	Excluded     string
	Minimum      string
	Invalid      string
	Chart        string
	Footer       string
	Empty        string
}

// RaceReportInput is the data needed to compose one A4 classification sheet.
type RaceReportInput struct {
	RaceName     string
	Organisation string
	ReleaseAt    string
	DistanceM    float64
	Generated    time.Time
	Labels       RaceReportLabels
	Rows         []RaceReportRow
	Arrived      int
	Excluded     int
	Minimum      int
	Valid        bool
	Qualified    int
}

const (
	raceReportMargin   = 14.0
	raceReportTableMax = 12
	raceReportChartMax = 8
)

// RaceReport composes a classification, a speed chart and the apurados count
// with the same IR the pedigree report uses. Only Rect, Text and Line elements
// are needed, so the PDF and the on-screen preview stay identical.
func RaceReport(in RaceReportInput) (*Document, error) {
	if strings.TrimSpace(in.RaceName) == "" ||
		strings.TrimSpace(in.Labels.Title) == "" ||
		strings.TrimSpace(in.Labels.Race) == "" {
		return nil, fmt.Errorf("doc: race report needs a race and translated labels")
	}
	ink := MustHex("#1f2933")
	muted := MustHex("#52606d")
	light := MustHex("#f0f3f5")
	navy := MustHex("#123c69")
	white := MustHex("#ffffff")
	accent := MustHex("#2b7a78")
	width := A4.WidthMM - 2*raceReportMargin

	d := &Document{Page: A4}
	d.Add(
		Rect{X: 0, Y: 0, W: A4.WidthMM, H: 30, Fill: &navy},
		Text{X: raceReportMargin, Y: 7, W: width, H: 11, Lines: []TextLine{{
			Text: in.Labels.Title, Font: SansBold, Size: 16, Color: white,
		}}},
		Text{X: raceReportMargin, Y: 19, W: width, H: 8, Lines: []TextLine{{
			Text: in.RaceName, Font: Sans, Size: 11, Color: white,
		}}},
	)

	details := []string{}
	if strings.TrimSpace(in.Organisation) != "" {
		details = append(details, in.Labels.Organisation+": "+in.Organisation)
	}
	if strings.TrimSpace(in.ReleaseAt) != "" {
		details = append(details, in.Labels.Date+": "+in.ReleaseAt)
	}
	if in.DistanceM > 0 {
		details = append(details, fmt.Sprintf("%s: %.0f %s", in.Labels.Distance,
			in.DistanceM, in.Labels.DistanceUnit))
	}
	if len(details) > 0 {
		d.Add(Text{X: raceReportMargin, Y: 33, W: width, H: 12, Lines: []TextLine{{
			Text: strings.Join(details, "   ·   "), Font: Sans, Size: 8, Color: muted,
		}}})
	}

	summary := []struct{ label, value string }{
		{in.Labels.Arrived, fmt.Sprintf("%d", in.Arrived)},
		{in.Labels.Excluded, fmt.Sprintf("%d", in.Excluded)},
		{in.Labels.Qualified, fmt.Sprintf("%d", in.Qualified)},
		{in.Labels.Minimum, fmt.Sprintf("%d", in.Minimum)},
	}
	boxW := (width - 9) / 4
	for i, item := range summary {
		x := raceReportMargin + float64(i)*(boxW+3)
		d.Add(
			Rect{X: x, Y: 50, W: boxW, H: 16, Fill: &light, Stroke: &muted, StrokeWidth: 0.3},
			Text{X: x + 2, Y: 51.5, W: boxW - 4, H: 5, Lines: []TextLine{{
				Text: item.label, Font: Sans, Size: 7, Color: muted,
			}}},
			Text{X: x + 2, Y: 57, W: boxW - 4, H: 8, Lines: []TextLine{{
				Text: item.value, Font: SansBold, Size: 11, Color: ink,
			}}},
		)
	}

	if !in.Valid {
		d.Add(Text{X: raceReportMargin, Y: 67, W: width, H: 5, Lines: []TextLine{{
			Text: in.Labels.Invalid, Font: SansBold, Size: 8, Color: accent,
		}}})
	}

	tableY := 72.0
	cols := []struct {
		label string
		x, w  float64
	}{
		{in.Labels.Position, raceReportMargin + 2, 12},
		{in.Labels.Ring, raceReportMargin + 16, 60},
		{in.Labels.Speed, raceReportMargin + 78, 50},
		{in.Labels.Flight, raceReportMargin + 130, 28},
		{in.Labels.Qualified, raceReportMargin + 160, 20},
	}
	d.Add(Rect{X: raceReportMargin, Y: tableY, W: width, H: 8, Fill: &navy})
	for _, col := range cols {
		d.Add(Text{X: col.x, Y: tableY + 1.5, W: col.w, H: 6, Lines: []TextLine{{
			Text: col.label, Font: SansBold, Size: 7, Color: white,
		}}})
	}
	if len(in.Rows) == 0 {
		d.Add(Text{X: raceReportMargin + 2, Y: tableY + 11, W: width - 4, H: 8, Lines: []TextLine{{
			Text: in.Labels.Empty, Font: Sans, Size: 9, Color: muted,
		}}})
	}
	for i, row := range in.Rows[:minInt(len(in.Rows), raceReportTableMax)] {
		y := tableY + 8 + float64(i)*8
		if i%2 == 1 {
			d.Add(Rect{X: raceReportMargin, Y: y, W: width, H: 8, Fill: &light})
		}
		values := []struct {
			text string
			x, w float64
		}{
			{fmt.Sprintf("%d", row.Position), cols[0].x, cols[0].w},
			{row.Ring, cols[1].x, cols[1].w},
			{fmt.Sprintf("%.*f %s", row.Digits, row.Speed, row.Unit), cols[2].x, cols[2].w},
			{fmt.Sprintf("%d %s", row.FlightS, in.Labels.FlightUnit), cols[3].x, cols[3].w},
			{"", cols[4].x, cols[4].w},
		}
		if row.Qualified {
			values[4].text = in.Labels.Yes
		}
		for _, value := range values {
			if value.text == "" {
				continue
			}
			d.Add(Text{X: value.x, Y: y + 1.5, W: value.w, H: 6, Lines: []TextLine{{
				Text: value.text, Font: Sans, Size: 7.5, Color: ink,
			}}})
		}
	}
	if len(in.Rows) > raceReportTableMax {
		d.Add(Text{X: raceReportMargin + width - 24, Y: tableY + 8 + raceReportTableMax*8 + 1,
			W: 24, H: 7, Align: AlignRight, Lines: []TextLine{{
				Text: fmt.Sprintf("+%d", len(in.Rows)-raceReportTableMax),
				Font: Sans, Size: 7, Color: muted,
			}}})
	}

	chartY := tableY + 8 + float64(minInt(len(in.Rows), raceReportTableMax))*8 + 10
	d.Add(Text{X: raceReportMargin, Y: chartY, W: width, H: 7, Lines: []TextLine{{
		Text: in.Labels.Chart, Font: SansBold, Size: 10, Color: ink,
	}}})
	chartRows := in.Rows[:minInt(len(in.Rows), raceReportChartMax)]
	peak := 0.0
	for _, row := range chartRows {
		if finiteSpeed(row.Speed) > peak {
			peak = finiteSpeed(row.Speed)
		}
	}
	if peak <= 0 {
		peak = 1
	}
	for i, row := range chartRows {
		y := chartY + 9 + float64(i)*9
		speed := finiteSpeed(row.Speed)
		barW := 95 * speed / peak
		d.Add(
			Text{X: raceReportMargin, Y: y, W: 58, H: 7, Lines: []TextLine{{
				Text: fmt.Sprintf("%d  %s", row.Position, row.Ring), Font: Sans, Size: 7, Color: ink,
			}}},
			Line{X1: raceReportMargin + 60, Y1: y + 6.5, X2: raceReportMargin + 158, Y2: y + 6.5,
				Width: 0.3, Color: light},
			Rect{X: raceReportMargin + 60, Y: y + 1.5, W: barW, H: 5, Fill: &accent},
			Text{X: raceReportMargin + 160, Y: y, W: 22, H: 7, Lines: []TextLine{{
				Text: fmt.Sprintf("%.*f", row.Digits, speed), Font: Sans, Size: 7, Color: muted,
			}}},
		)
	}

	d.Add(
		Line{X1: raceReportMargin, Y1: 278, X2: A4.WidthMM - raceReportMargin, Y2: 278,
			Width: 0.4, Color: muted},
		Text{X: raceReportMargin, Y: 281, W: width, H: 7, Lines: []TextLine{{
			Text: fmt.Sprintf("%s %s", in.Labels.Footer, in.Generated.Format("2006-01-02 15:04")),
			Font: Sans, Size: 7, Color: muted,
		}}},
	)
	return d, nil
}

func finiteSpeed(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
