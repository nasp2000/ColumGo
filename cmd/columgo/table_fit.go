// SPDX-License-Identifier: MIT

package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// fitColumns sizes every column to its header and widest visible cell so text
// never overlaps the next column. Very long values are capped and clipped with
// an ellipsis by the cell renderer.
func fitColumns(table *widget.Table, header []string, rows int, cell func(row, col int) string) {
	for col, width := range columnWidths(header, rows, cell) {
		table.SetColumnWidth(col, width)
	}
}

func columnWidths(header []string, rows int, cell func(row, col int) string) []float32 {
	const minWidth, maxWidth float32 = 56, 420
	widths := make([]float32, len(header))
	for col, heading := range header {
		width := fyne.MeasureText(heading, theme.TextSize(), fyne.TextStyle{Bold: true}).Width + 24
		if width < minWidth {
			width = minWidth
		}
		for row := 0; row < rows; row++ {
			if w := fyne.MeasureText(cell(row, col), theme.TextSize(), fyne.TextStyle{}).Width + 24; w > width {
				width = w
			}
		}
		if width > maxWidth {
			width = maxWidth
		}
		widths[col] = width
	}
	return widths
}
