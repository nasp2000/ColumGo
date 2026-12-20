// SPDX-License-Identifier: MIT

package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/service"
)

func TestTreeCardLabelsStayInsideCard(t *testing.T) {
	test.NewApp()

	// Typical case: a full ring and a name fit inside the card width.
	card := newTreeCard(nil, service.TreeNode{Ring: "GBR 2018 5550001", Name: "North"}, nil)
	ringWidth := fyne.MeasureText("GBR 2018 5550001", theme.TextSize(), fyne.TextStyle{Bold: true}).Width
	available := treeCardW - 48 - 4*theme.Padding() - theme.InnerPadding()
	if ringWidth > available {
		t.Fatalf("ring width %.1f exceeds available %.1f in card %.1f", ringWidth, available, treeCardW)
	}
	if card.ringLbl.Text != "GBR 2018 5550001" || card.nameLbl.Text != "North" {
		t.Fatalf("unexpected labels: ring=%q name=%q", card.ringLbl.Text, card.nameLbl.Text)
	}

	// Limit case: a very long ring is truncated instead of overflowing.
	long := newTreeCard(nil, service.TreeNode{Ring: strings.Repeat("9", 60), Name: strings.Repeat("Long ", 20)}, nil)
	for _, lbl := range []*widget.Label{long.ringLbl, long.nameLbl} {
		if lbl.Truncation != fyne.TextTruncateEllipsis {
			t.Fatalf("long label truncation = %v, want ellipsis", lbl.Truncation)
		}
		if lbl.MinSize().Width > treeCardW {
			t.Fatalf("long label min width %.1f exceeds card %.1f", lbl.MinSize().Width, treeCardW)
		}
	}

	// Invalid/degenerate case: an empty node still has a safe placeholder label.
	empty := newTreeCard(nil, service.TreeNode{}, nil)
	if empty.nameLbl.Text != "—" {
		t.Fatalf("empty name label = %q, want dash", empty.nameLbl.Text)
	}
	if empty.ringLbl.Truncation != fyne.TextTruncateEllipsis || empty.nameLbl.Truncation != fyne.TextTruncateEllipsis {
		t.Fatal("empty card labels must truncate inside the card")
	}
}
