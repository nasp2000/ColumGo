// SPDX-License-Identifier: MIT

package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

// Typical case: a wide cell widens its column past the header and a short
// column keeps the readable minimum.
func TestColumnWidthsTypical(t *testing.T) {
	test.NewApp()
	header := []string{"Anilha", "Nome", "Sexo"}
	rows := [][]string{
		{"POR 2024 123456789", "Alça comprida de teste", "M"},
		{"POR 24 1", "Alça", "F"},
	}
	widths := columnWidths(header, len(rows), func(row, col int) string { return rows[row][col] })
	if len(widths) != len(header) {
		t.Fatalf("widths = %v", widths)
	}
	if want := fyne.MeasureText(rows[0][0], theme.TextSize(), fyne.TextStyle{}).Width + 24; widths[0] < want {
		t.Fatalf("ring width = %.1f, want at least %.1f", widths[0], want)
	}
	if widths[2] < 56 {
		t.Fatalf("sex width = %.1f, want at least 56", widths[2])
	}
	if widths[1] < widths[0] && len(rows[0][1]) > len(rows[0][0]) {
		t.Fatalf("name column did not follow its longer text: %v", widths)
	}
}

// Limit case: an enormous value is capped and an empty header still gets the
// minimum width, so nothing grows the table beyond a usable scroll width.
func TestColumnWidthsLimits(t *testing.T) {
	test.NewApp()
	widths := columnWidths([]string{"Nome", ""}, 1, func(_, col int) string {
		if col == 0 {
			return strings.Repeat("A", 400)
		}
		return ""
	})
	if widths[0] != 420 || widths[1] != 56 {
		t.Fatalf("widths = %v, want [420 56]", widths)
	}
}

// Invalid case: no columns and no rows produce no widths and never call the
// cell callback.
func TestColumnWidthsInvalid(t *testing.T) {
	called := false
	if widths := columnWidths(nil, 5, func(int, int) string { called = true; return "x" }); len(widths) != 0 {
		t.Fatalf("widths = %v", widths)
	}
	if called {
		t.Fatal("cell callback ran without columns")
	}
	if widths := columnWidths([]string{"A", "B"}, 0, func(int, int) string { called = true; return "x" }); len(widths) != 2 || called {
		t.Fatalf("widths = %v called=%v", widths, called)
	}
}
