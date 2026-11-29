// SPDX-License-Identifier: MIT

package doc

import (
	"math"
	"strings"
	"testing"
	"time"
)

func raceReportLabels() RaceReportLabels {
	return RaceReportLabels{
		Title: "Classificação", Race: "Concurso", Organisation: "Organização",
		Distance: "Distância", DistanceUnit: "m", Date: "Solta", Position: "Pos", Ring: "Anilha",
		Speed: "Velocidade", Flight: "Voo", FlightUnit: "s", Qualified: "Apurados", Yes: "Sim",
		Arrived: "Chegados", Excluded: "Excluídos", Minimum: "Mínimo", Invalid: "Classificação inválida",
		Chart: "Velocidades", Footer: "Gerado em", Empty: "Sem chegadas registadas",
	}
}

// Typical case: the report keeps the classification order, marks apurados and
// draws one speed bar per ranked bird; the PDF stays one A4 page.
func TestRaceReportClassificationAndChart(t *testing.T) {
	in := RaceReportInput{
		RaceName: "Clássico", Organisation: "Norte", ReleaseAt: "2026-05-01T08:00",
		DistanceM: 500000, Generated: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC),
		Labels: raceReportLabels(), Arrived: 3, Excluded: 0, Minimum: 1,
		Valid: true, Qualified: 2,
		Rows: []RaceReportRow{
			{Position: 1, Ring: "POR 24 7000402", Speed: 10000, Unit: "m/min", Digits: 1, FlightS: 3000, Qualified: true},
			{Position: 2, Ring: "POR 24 7000403", Speed: 8333.3, Unit: "m/min", Digits: 1, FlightS: 3600, Qualified: true},
			{Position: 3, Ring: "POR 24 7000401", Speed: 5000, Unit: "m/min", Digits: 1, FlightS: 6000},
		},
	}
	d, err := RaceReport(in)
	if err != nil {
		t.Fatal(err)
	}
	if d.Page != A4 || len(d.Elements) < 20 {
		t.Fatalf("document = %+v, elements = %d", d.Page, len(d.Elements))
	}
	bars, texts := 0, 0
	for _, element := range d.Elements {
		switch v := element.(type) {
		case Rect:
			if v.Fill != nil && v.W > 0 {
				bars++
			}
		case Text:
			texts++
			for _, line := range v.Lines {
				if line.Text == in.Rows[0].Ring || line.Text == in.Rows[1].Ring ||
					line.Text == in.Rows[2].Ring {
					texts++
				}
			}
		case Line:
			if math.IsNaN(v.X1) || math.IsNaN(v.Y2) {
				t.Fatalf("NaN line = %+v", v)
			}
		}
	}
	if bars < 3 || texts < 6 {
		t.Fatalf("bars = %d, text blocks = %d", bars, texts)
	}
	pdf, err := RenderPDF(d)
	if err != nil {
		t.Fatal(err)
	}
	got := pdfPageText(t, pdf)
	for _, want := range []string{"Classificação", "Clássico", "Apurados", "POR 24 7000402", "Velocidades"} {
		if !strings.Contains(got, want) {
			t.Fatalf("PDF text missing %q: %q", want, got)
		}
	}
}

// Limit cases: a race with no arrivals still yields a printable sheet, one
// arrival yields one bar, and a longer list is truncated without bad geometry.
func TestRaceReportLimits(t *testing.T) {
	base := RaceReportInput{RaceName: "Sem chegadas", Labels: raceReportLabels(),
		Generated: time.Now(), Minimum: 2}
	empty, err := RaceReport(base)
	if err != nil || len(empty.Elements) == 0 {
		t.Fatalf("empty report = %+v, %v", empty, err)
	}
	if _, err := RenderPDF(empty); err != nil {
		t.Fatalf("empty report PDF: %v", err)
	}

	one := base
	one.RaceName = "Um pombo"
	one.Valid, one.Qualified, one.Arrived = true, 1, 1
	one.Rows = []RaceReportRow{{Position: 1, Ring: "A", Speed: 900, Unit: "m/min", Digits: 1, FlightS: 60, Qualified: true}}
	single, err := RaceReport(one)
	if err != nil || !containsText(single, "A") {
		t.Fatalf("single report = %+v, %v", single, err)
	}

	long := one
	long.RaceName = "Muitos pombos"
	long.Rows = make([]RaceReportRow, 20)
	for i := range long.Rows {
		long.Rows[i] = RaceReportRow{Position: i + 1, Ring: string(rune('A' + i)),
			Speed: 100 + float64(i), Unit: "m/min", Digits: 1, FlightS: i + 1}
	}
	many, err := RaceReport(long)
	if err != nil || !containsText(many, "+8") {
		t.Fatalf("truncated report = %+v, %v", many, err)
	}
	for _, element := range many.Elements {
		switch v := element.(type) {
		case Rect:
			if math.IsNaN(v.X) || math.IsNaN(v.Y) || math.IsNaN(v.W) || math.IsNaN(v.H) {
				t.Fatalf("invalid rect = %+v", v)
			}
		case Text:
			if math.IsNaN(v.X) || v.Y > 297 {
				t.Fatalf("invalid text = %+v", v)
			}
		}
	}
}

// Invalid input: without a race or translated labels the composer rejects the
// request instead of emitting a half-empty sheet.
func TestRaceReportRejectsMissingInput(t *testing.T) {
	labels := raceReportLabels()
	for _, in := range []RaceReportInput{
		{Labels: labels},
		{RaceName: "Clássico"},
		{RaceName: "Clássico", Labels: RaceReportLabels{Race: "Concurso"}},
	} {
		if _, err := RaceReport(in); err == nil {
			t.Fatalf("RaceReport(%+v) should fail", in)
		}
	}
}

func containsText(d *Document, want string) bool {
	for _, element := range d.Elements {
		text, ok := element.(Text)
		if !ok {
			continue
		}
		for _, line := range text.Lines {
			if line.Text == want {
				return true
			}
		}
	}
	return false
}
