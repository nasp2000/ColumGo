// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/core/coi"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
)

var coiFieldKeys = [7]string{
	"tools.coi.field.self", "tools.coi.field.sire", "tools.coi.field.dam",
	"tools.coi.field.sire.sire", "tools.coi.field.sire.dam",
	"tools.coi.field.dam.sire", "tools.coi.field.dam.dam",
}

// coiCalculator is the pair inbreeding calculator. A side holds the bird and
// its ancestors up to grandparents, filled from the store or typed by hand.
type coiCalculator struct {
	cat      *i18n.Catalog
	dbPath   string
	malePick *widget.Select
	femPick  *widget.Select
	male     [7]*widget.Entry
	female   [7]*widget.Entry
	result   *widget.Label
	byLabel  map[string]string
	content  fyne.CanvasObject
}

func newCOICalculator(cat *i18n.Catalog, dbPath string) *coiCalculator {
	c := &coiCalculator{cat: cat, dbPath: dbPath, byLabel: map[string]string{}}
	makeSide := func(headingKey string, entries *[7]*widget.Entry) fyne.CanvasObject {
		heading := widget.NewLabelWithStyle(cat.T(headingKey), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		items := []fyne.CanvasObject{heading}
		for i := range entries {
			entries[i] = widget.NewEntry()
			label := widget.NewLabel(cat.T(coiFieldKeys[i]))
			items = append(items, label, entries[i])
		}
		return container.NewVBox(items...)
	}
	left := makeSide("tools.coi.male", &c.male)
	right := makeSide("tools.coi.female", &c.female)
	c.malePick = widget.NewSelect([]string{}, func(choice string) {
		if ring := c.byLabel[choice]; ring != "" {
			c.fillFromDB(0, ring)
		}
	})
	c.femPick = widget.NewSelect([]string{}, func(choice string) {
		if ring := c.byLabel[choice]; ring != "" {
			c.fillFromDB(1, ring)
		}
	})
	pickHint := cat.T("tools.coi.pick")
	for _, pick := range []*widget.Select{c.malePick, c.femPick} {
		pick.PlaceHolder = pickHint
	}
	rows, err := service.Pigeons(dbPath, "")
	if err == nil {
		options := make([]string, 0, len(rows))
		for _, bird := range rows {
			label := service.PigeonLabel(bird)
			c.byLabel[label] = bird.Ring
			options = append(options, label)
		}
		c.malePick.Options = options
		c.femPick.Options = options
	}
	left = container.NewVBox(c.malePick, left)
	right = container.NewVBox(c.femPick, right)

	c.result = widget.NewLabel(cat.T("tools.coi.result.empty"))
	c.result.Alignment = fyne.TextAlignLeading
	c.result.Wrapping = fyne.TextWrapWord
	resultTitle := widget.NewLabelWithStyle(cat.T("tools.coi.result.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})

	calcBtn := widget.NewButtonWithIcon(cat.T("tools.coi.calculate"), theme.ConfirmIcon(), func() { c.calculate() })
	calcBtn.Importance = widget.HighImportance
	exampleBtn := widget.NewButton(cat.T("tools.coi.example"), func() { c.example() })
	clearBtn := widget.NewButton(cat.T("tools.coi.clear"), func() { c.clear() })
	buttons := container.NewHBox(calcBtn, exampleBtn, clearBtn)
	hint := widget.NewLabel(cat.T("tools.coi.hint"))
	hint.Wrapping = fyne.TextWrapWord

	body := container.NewVBox(
		container.NewGridWithColumns(2, left, right),
		hint,
		buttons,
		widget.NewSeparator(),
		resultTitle,
		c.result,
	)
	scroll := container.NewVScroll(container.NewPadded(body))
	scroll.SetMinSize(fyne.NewSize(820, 560))
	c.content = scroll
	return c
}

func (c *coiCalculator) fill(side int, data coi.CalculatorSide) {
	entries := &c.male
	if side == 1 {
		entries = &c.female
	}
	values := [7]string{data.Self, data.Sire, data.Dam, data.SireSire, data.SireDam, data.DamSire, data.DamDam}
	for i, value := range values {
		entries[i].SetText(value)
	}
}

func (c *coiCalculator) fillFromDB(side int, ring string) {
	data, _, err := service.PigeonCalculatorSide(c.dbPath, ring)
	if err != nil {
		c.result.SetText(c.cat.T("tools.coi.error.missing"))
		return
	}
	c.fill(side, data)
	c.result.SetText(c.cat.T("tools.coi.result.empty"))
}

func (c *coiCalculator) input() coi.CalculatorInput {
	read := func(entries *[7]*widget.Entry) coi.CalculatorSide {
		return coi.CalculatorSide{
			Self: entries[0].Text, Sire: entries[1].Text, Dam: entries[2].Text,
			SireSire: entries[3].Text, SireDam: entries[4].Text,
			DamSire: entries[5].Text, DamDam: entries[6].Text,
		}
	}
	return coi.CalculatorInput{Male: read(&c.male), Female: read(&c.female)}
}

func (c *coiCalculator) calculate() {
	in := c.input()
	value, err := in.Inbreeding()
	if err != nil {
		switch {
		case errors.Is(err, coi.ErrCalculatorParents):
			c.result.SetText(c.cat.T("tools.coi.error.parents"))
		case errors.Is(err, coi.ErrCalculatorSame):
			c.result.SetText(c.cat.T("tools.coi.error.same"))
		case errors.Is(err, coi.ErrCalculatorConflict):
			c.result.SetText(c.cat.T("tools.coi.error.conflict"))
		default:
			c.result.SetText(c.cat.T("common.error"))
		}
		return
	}
	message := c.cat.Tf("tools.coi.result", value*100)
	if shared := in.SharedAncestors(); len(shared) > 0 {
		message += "\n" + c.cat.Tf("tools.coi.shared", strings.Join(shared, ", "))
	} else {
		message += "\n" + c.cat.T("tools.coi.no.shared")
	}
	c.result.SetText(message)
}

func (c *coiCalculator) example() {
	c.fill(0, coi.CalculatorSide{
		Self: "Macho Exemplo", Sire: "Irmão 1", SireSire: "Avô Paterno", SireDam: "Avó Paterna",
	})
	c.fill(1, coi.CalculatorSide{
		Self: "Fêmea Exemplo", Sire: "Irmão 2", SireSire: "Avô Paterno", SireDam: "Avó Paterna",
	})
	c.calculate()
}

func (c *coiCalculator) clear() {
	for i := range c.male {
		c.male[i].SetText("")
		c.female[i].SetText("")
	}
	c.malePick.ClearSelected()
	c.femPick.ClearSelected()
	c.result.SetText(c.cat.T("tools.coi.result.empty"))
}

func showConsanguinityCalculator(w fyne.Window, cat *i18n.Catalog, dbPath, ring string) *dialog.CustomDialog {
	c := newCOICalculator(cat, dbPath)
	if strings.TrimSpace(ring) != "" {
		if side, sex, err := service.PigeonCalculatorSide(dbPath, ring); err == nil {
			if sex == "F" {
				c.fill(1, side)
			} else {
				c.fill(0, side)
			}
		}
	}
	d := dialog.NewCustom(cat.T("tools.coi.title"), cat.T("common.close"), c.content, w)
	d.Resize(fyne.NewSize(900, 680))
	d.Show()
	return d
}
