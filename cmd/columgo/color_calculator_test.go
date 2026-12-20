// SPDX-License-Identifier: MIT

package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/nasp2000/columgo/internal/core/genetics"
	"github.com/nasp2000/columgo/internal/i18n"
)

func TestColorCalculatorDefaults(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	c := newColorCalculator(cat)
	if !strings.Contains(c.result.Text, "Calcular") {
		t.Fatalf("initial result = %q", c.result.Text)
	}
	c.calculate()
	if !strings.Contains(c.result.Text, "Azul Barrado — 50.00%") {
		t.Fatalf("default result = %q", c.result.Text)
	}
}

func TestColorCalculatorHiddenOptionsAndBaseInheritance(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	c := newColorCalculator(cat)
	if options := c.maleHidden.Options; len(options) != 2 || options[0] != cat.T("tools.colors.hidden.none") ||
		options[1] != cat.T("tools.colors.base."+genetics.BaseBrown) {
		t.Fatalf("blue hidden options = %v", options)
	}
	c.maleBase.SetSelected(cat.T("tools.colors.base." + genetics.BaseAshRed))
	options := c.maleHidden.Options
	if len(options) != 3 || options[1] != cat.T("tools.colors.base."+genetics.BaseBlue) ||
		options[2] != cat.T("tools.colors.base."+genetics.BaseBrown) {
		t.Fatalf("ash red hidden options = %v", options)
	}
	c.maleHidden.SetSelected(cat.T("tools.colors.base." + genetics.BaseBlue))
	c.calculate()
	for _, want := range []string{
		"Vermelho cinzento Barrado — 25.00%",
		"Azul Barrado — 25.00%",
		cat.T("tools.colors.result.females"),
	} {
		if !strings.Contains(c.result.Text, want) {
			t.Fatalf("result missing %q:\n%s", want, c.result.Text)
		}
	}
}

func TestColorCalculatorSpreadAndInvalid(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	c := newColorCalculator(cat)
	c.maleSpread.SetSelected(cat.T("tools.colors.spread.yes"))
	c.calculate()
	if !strings.Contains(c.result.Text, "Preto — 25.00%") || !strings.Contains(c.result.Text, "Azul Barrado — 25.00%") {
		t.Fatalf("spread result = %q", c.result.Text)
	}
	c.maleBase.ClearSelected()
	c.calculate()
	if c.result.Text != cat.T("tools.colors.error.invalid") {
		t.Fatalf("invalid result = %q", c.result.Text)
	}
}
