// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/core/genetics"
	"github.com/nasp2000/columgo/internal/i18n"
)

var (
	colorBaseOrder    = []string{genetics.BaseAshRed, genetics.BaseBlue, genetics.BaseBrown}
	colorPatternOrder = []string{genetics.PatternDarkCheck, genetics.PatternCheck, genetics.PatternBar, genetics.PatternBarless}
)

type colorCalculator struct {
	cat        *i18n.Catalog
	maleBase   *widget.Select
	maleHidden *widget.Select
	malePat    *widget.Select
	maleHPat   *widget.Select
	maleSpread *widget.Select
	femBase    *widget.Select
	femPat     *widget.Select
	femHPat    *widget.Select
	femSpread  *widget.Select
	result     *widget.Label
	content    fyne.CanvasObject
}

func colorOptions(cat *i18n.Catalog, prefix string, order []string) []string {
	out := make([]string, 0, len(order))
	for _, code := range order {
		out = append(out, cat.T(prefix+code))
	}
	return out
}

func colorCode(cat *i18n.Catalog, prefix string, order []string, selected string) string {
	for _, code := range order {
		if cat.T(prefix+code) == selected {
			return code
		}
	}
	return ""
}

func hiddenColorOptions(cat *i18n.Catalog, prefix string, order []string, visible string) []string {
	options := []string{cat.T("tools.colors.hidden.none")}
	for i, code := range order {
		if code == visible {
			for _, lower := range order[i+1:] {
				options = append(options, cat.T(prefix+lower))
			}
			break
		}
	}
	return options
}

func refreshHiddenColor(cat *i18n.Catalog, visible, hidden *widget.Select, prefix string, order []string) {
	visibleCode := colorCode(cat, prefix, order, visible.Selected)
	options := hiddenColorOptions(cat, prefix, order, visibleCode)
	current := hidden.Selected
	hidden.Options = options
	hidden.Refresh()
	for _, option := range options {
		if option == current {
			hidden.SetSelected(option)
			return
		}
	}
	hidden.SetSelected(options[0])
}

func newColorCalculator(cat *i18n.Catalog) *colorCalculator {
	c := &colorCalculator{cat: cat}
	baseLabels := colorOptions(cat, "tools.colors.base.", colorBaseOrder)
	patternLabels := colorOptions(cat, "tools.colors.pattern.", colorPatternOrder)
	spreadLabels := []string{cat.T("tools.colors.spread.none"), cat.T("tools.colors.spread.yes")}
	none := cat.T("tools.colors.hidden.none")

	c.maleBase = widget.NewSelect(baseLabels, nil)
	c.malePat = widget.NewSelect(patternLabels, nil)
	c.maleSpread = widget.NewSelect(spreadLabels, nil)
	c.maleHidden = widget.NewSelect([]string{none}, nil)
	c.maleHPat = widget.NewSelect([]string{none}, nil)
	c.femBase = widget.NewSelect(baseLabels, nil)
	c.femPat = widget.NewSelect(patternLabels, nil)
	c.femSpread = widget.NewSelect(spreadLabels, nil)
	c.femHPat = widget.NewSelect([]string{none}, nil)

	c.maleBase.SetSelected(cat.T("tools.colors.base." + genetics.BaseBlue))
	c.malePat.SetSelected(cat.T("tools.colors.pattern." + genetics.PatternBar))
	c.maleSpread.SetSelected(spreadLabels[0])
	c.femBase.SetSelected(cat.T("tools.colors.base." + genetics.BaseBlue))
	c.femPat.SetSelected(cat.T("tools.colors.pattern." + genetics.PatternBar))
	c.femSpread.SetSelected(spreadLabels[0])
	c.maleBase.OnChanged = func(string) {
		refreshHiddenColor(cat, c.maleBase, c.maleHidden, "tools.colors.base.", colorBaseOrder)
	}
	c.malePat.OnChanged = func(string) {
		refreshHiddenColor(cat, c.malePat, c.maleHPat, "tools.colors.pattern.", colorPatternOrder)
	}
	c.femPat.OnChanged = func(string) {
		refreshHiddenColor(cat, c.femPat, c.femHPat, "tools.colors.pattern.", colorPatternOrder)
	}
	refreshHiddenColor(cat, c.maleBase, c.maleHidden, "tools.colors.base.", colorBaseOrder)
	refreshHiddenColor(cat, c.malePat, c.maleHPat, "tools.colors.pattern.", colorPatternOrder)
	refreshHiddenColor(cat, c.femPat, c.femHPat, "tools.colors.pattern.", colorPatternOrder)

	field := func(labelKey string, obj fyne.CanvasObject) fyne.CanvasObject {
		l := widget.NewLabel(cat.T(labelKey))
		l.TextStyle = fyne.TextStyle{Bold: true}
		return container.NewVBox(l, obj)
	}
	note := func(key string) *widget.Label {
		l := widget.NewLabel(cat.T(key))
		l.Wrapping = fyne.TextWrapWord
		return l
	}
	maleCol := container.NewVBox(
		widget.NewLabelWithStyle(cat.T("tools.colors.male"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		field("tools.colors.base", c.maleBase),
		field("tools.colors.hidden.base", c.maleHidden),
		field("tools.colors.pattern", c.malePat),
		field("tools.colors.hidden.pattern", c.maleHPat),
		field("tools.colors.spread", c.maleSpread),
		note("tools.colors.spread.note"),
	)
	femaleCol := container.NewVBox(
		widget.NewLabelWithStyle(cat.T("tools.colors.female"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		field("tools.colors.base", c.femBase),
		note("tools.colors.female.note"),
		field("tools.colors.pattern", c.femPat),
		field("tools.colors.hidden.pattern", c.femHPat),
		field("tools.colors.spread", c.femSpread),
	)

	c.result = widget.NewLabel(cat.T("tools.colors.result.empty"))
	c.result.Alignment = fyne.TextAlignLeading
	c.result.Wrapping = fyne.TextWrapWord
	calcBtn := widget.NewButtonWithIcon(cat.T("tools.colors.calculate"), theme.ConfirmIcon(), func() { c.calculate() })
	calcBtn.Importance = widget.HighImportance
	rulesTitle := widget.NewLabelWithStyle(cat.T("tools.colors.rules.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	body := container.NewVBox(
		widget.NewLabel(cat.T("tools.colors.subtitle")),
		widget.NewSeparator(),
		container.NewGridWithColumns(2, maleCol, femaleCol),
		calcBtn,
		widget.NewSeparator(),
		widget.NewLabelWithStyle(cat.T("tools.colors.result.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		c.result,
		widget.NewSeparator(),
		rulesTitle,
		note("tools.colors.rules.text"),
	)
	scroll := container.NewVScroll(container.NewPadded(body))
	scroll.SetMinSize(fyne.NewSize(720, 600))
	c.content = scroll
	return c
}

func (c *colorCalculator) input() genetics.Input {
	base := func(sel *widget.Select) string {
		return colorCode(c.cat, "tools.colors.base.", colorBaseOrder, sel.Selected)
	}
	pattern := func(sel *widget.Select) string {
		return colorCode(c.cat, "tools.colors.pattern.", colorPatternOrder, sel.Selected)
	}
	hidden := func(sel *widget.Select, prefix string, order []string) string {
		return colorCode(c.cat, prefix, order, sel.Selected)
	}
	spread := func(sel *widget.Select) bool {
		return sel.Selected == c.cat.T("tools.colors.spread.yes")
	}
	return genetics.Input{
		Male: genetics.Parent{
			Base: base(c.maleBase), HiddenBase: hidden(c.maleHidden, "tools.colors.base.", colorBaseOrder),
			Pattern: pattern(c.malePat), HiddenPattern: hidden(c.maleHPat, "tools.colors.pattern.", colorPatternOrder),
			Spread: spread(c.maleSpread),
		},
		Female: genetics.Parent{
			Base: base(c.femBase), Pattern: pattern(c.femPat),
			HiddenPattern: hidden(c.femHPat, "tools.colors.pattern.", colorPatternOrder),
			Spread:        spread(c.femSpread),
		},
	}
}

func (c *colorCalculator) outcomeLabel(o genetics.Outcome) string {
	base := c.cat.T("tools.colors.base." + o.Base)
	if o.Spread {
		if o.Base == genetics.BaseBlue {
			return c.cat.T("tools.colors.color.black")
		}
		return base + " (" + c.cat.T("tools.colors.spread.yes") + ")"
	}
	return base + " " + c.cat.T("tools.colors.pattern."+o.Pattern)
}

func (c *colorCalculator) calculate() {
	outcomes, err := genetics.Calculate(c.input())
	if err != nil {
		c.result.SetText(c.cat.T("tools.colors.error.invalid"))
		return
	}
	var male, female []string
	for _, o := range outcomes {
		line := fmt.Sprintf("%s — %.2f%%", c.outcomeLabel(o), o.Probability*100)
		if o.Sex == genetics.SexMale {
			male = append(male, line)
		} else {
			female = append(female, line)
		}
	}
	c.result.SetText(strings.Join([]string{
		c.cat.T("tools.colors.result.males") + "\n" + strings.Join(male, "\n"),
		c.cat.T("tools.colors.result.females") + "\n" + strings.Join(female, "\n"),
	}, "\n\n"))
}

func showColorCalculator(w fyne.Window, cat *i18n.Catalog) *dialog.CustomDialog {
	c := newColorCalculator(cat)
	d := dialog.NewCustom(cat.T("tools.colors.title"), cat.T("common.close"), c.content, w)
	d.Resize(fyne.NewSize(820, 700))
	d.Show()
	return d
}
