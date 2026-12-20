// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// BreedingView shows the planned and active pairs. Planning and activation
// use the same store rules as the CLI; the table refreshes from the database.
type BreedingView struct {
	Content     fyne.CanvasObject
	Table       *widget.Table
	ClutchTable *widget.Table
	Season      *widget.Entry
	Cock        *widget.Select
	Hen         *widget.Select
	Nest        *widget.Entry
	Start       *widget.Entry
	Eggs        *widget.Entry
	Lay         *widget.Entry
	Hatch       *widget.Entry
	Rings       *widget.Entry
	Notes       *widget.Entry
	Fertility   *widget.Label
	Message     *widget.Label
	Buttons     map[string]*tipButton

	w              fyne.Window
	cat            *i18n.Catalog
	dbPath         string
	rows           []service.BreedingPairRow
	clutches       []store.Clutch
	birds          []store.Pigeon
	birdIDs        []string
	header         []string
	clutchHeader   []string
	selectedID     string
	selectedClutch string
	boot           <-chan struct{}
}

func breedingTab(w fyne.Window, cat *i18n.Catalog, dbPath string) *BreedingView {
	v := &BreedingView{
		w: w, cat: cat, dbPath: dbPath,
		header: []string{
			cat.T("breeding.column.season"), cat.T("breeding.column.cock"),
			cat.T("breeding.column.hen"), cat.T("breeding.column.status"),
			cat.T("breeding.column.nest"), cat.T("breeding.column.start"),
		},
		clutchHeader: []string{
			cat.T("breeding.column.lay"), cat.T("breeding.column.eggs"),
			cat.T("breeding.column.hatched"), cat.T("breeding.column.hatch"),
		},
		Buttons: map[string]*tipButton{},
	}
	v.Season = widget.NewEntry()
	v.Season.SetPlaceHolder(cat.T("breeding.field.season"))
	v.Cock = widget.NewSelect([]string{}, func(string) {})
	v.Hen = widget.NewSelect([]string{}, func(string) {})
	v.Nest = widget.NewEntry()
	v.Nest.SetPlaceHolder(cat.T("breeding.field.nest"))
	v.Start = widget.NewEntry()
	v.Start.SetText(time.Now().Format("2006-01-02"))
	v.Start.SetPlaceHolder(cat.T("breeding.field.start"))
	v.Eggs = widget.NewEntry()
	v.Eggs.SetPlaceHolder(cat.T("breeding.field.eggs"))
	v.Lay = widget.NewEntry()
	v.Lay.SetPlaceHolder(cat.T("breeding.field.lay"))
	v.Hatch = widget.NewEntry()
	v.Hatch.SetPlaceHolder(cat.T("breeding.field.hatch"))
	v.Rings = widget.NewEntry()
	v.Rings.SetPlaceHolder(cat.T("breeding.field.rings"))
	v.Notes = widget.NewEntry()
	v.Notes.SetPlaceHolder(cat.T("breeding.field.notes"))
	v.Fertility = widget.NewLabel("")
	v.Message = widget.NewLabel("")
	v.Message.Wrapping = fyne.TextWrapWord

	v.Table = widget.NewTable(
		func() (int, int) { return len(v.rows) + 1, len(v.header) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			label := o.(*widget.Label)
			label.Truncation = fyne.TextTruncateEllipsis
			if id.Row == 0 {
				label.TextStyle = fyne.TextStyle{Bold: true}
				label.SetText(v.header[id.Col])
				return
			}
			label.TextStyle = fyne.TextStyle{}
			label.SetText(v.cell(id.Row-1, id.Col))
		},
	)
	v.Table.SetColumnWidth(0, 140)
	v.Table.SetColumnWidth(1, 180)
	v.Table.SetColumnWidth(2, 180)
	v.Table.SetColumnWidth(3, 110)
	v.Table.SetColumnWidth(4, 130)
	v.Table.SetColumnWidth(5, 120)
	v.Table.SetRowHeight(0, 34)
	v.Table.OnSelected = func(id widget.TableCellID) {
		if id.Row > 0 && id.Row <= len(v.rows) {
			v.selectedID = v.rows[id.Row-1].ID
			v.loadDetails(v.selectedID)
		}
	}

	v.ClutchTable = widget.NewTable(
		func() (int, int) { return len(v.clutches) + 1, len(v.clutchHeader) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			label := o.(*widget.Label)
			label.Truncation = fyne.TextTruncateEllipsis
			if id.Row == 0 {
				label.TextStyle = fyne.TextStyle{Bold: true}
				label.SetText(v.clutchHeader[id.Col])
				return
			}
			label.TextStyle = fyne.TextStyle{}
			label.SetText(v.clutchCell(id.Row-1, id.Col))
		},
	)
	v.ClutchTable.SetColumnWidth(0, 130)
	v.ClutchTable.SetColumnWidth(1, 80)
	v.ClutchTable.SetColumnWidth(2, 100)
	v.ClutchTable.SetColumnWidth(3, 130)
	v.ClutchTable.SetRowHeight(0, 30)
	v.ClutchTable.OnSelected = func(id widget.TableCellID) {
		if id.Row > 0 && id.Row <= len(v.clutches) {
			v.selectedClutch = v.clutches[id.Row-1].ID
		}
	}

	v.Buttons["plan"] = newTipButton(cat.T("breeding.plan"), cat.T("tip.breeding.plan"), func() { v.plan() })
	v.Buttons["activate"] = newTipButton(cat.T("breeding.activate"), cat.T("tip.breeding.activate"), func() { v.activate() })
	v.Buttons["clutch"] = newTipButton(cat.T("breeding.clutch.record"), cat.T("tip.breeding.clutch"), func() { v.recordClutch() })
	v.Buttons["offspring"] = newTipButton(cat.T("breeding.offspring.record"), cat.T("tip.breeding.offspring"), func() { v.registerOffspring() })

	title := widget.NewLabelWithStyle(cat.T("breeding.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	form := container.NewVBox(
		widget.NewForm(
			widget.NewFormItem(cat.T("breeding.field.season"), v.Season),
			widget.NewFormItem(cat.T("breeding.field.cock"), v.Cock),
			widget.NewFormItem(cat.T("breeding.field.hen"), v.Hen),
			widget.NewFormItem(cat.T("breeding.field.nest"), v.Nest),
			widget.NewFormItem(cat.T("breeding.field.start"), v.Start),
		),
		container.NewHBox(v.Buttons["plan"], v.Buttons["activate"]),
		v.Message,
	)
	clutchTitle := widget.NewLabelWithStyle(cat.T("breeding.clutches"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	clutchForm := container.NewVBox(
		clutchTitle,
		v.ClutchTable,
		widget.NewForm(
			widget.NewFormItem(cat.T("breeding.field.eggs"), v.Eggs),
			widget.NewFormItem(cat.T("breeding.field.lay"), v.Lay),
			widget.NewFormItem(cat.T("breeding.field.hatch"), v.Hatch),
			widget.NewFormItem(cat.T("breeding.field.rings"), v.Rings),
			widget.NewFormItem(cat.T("breeding.field.notes"), v.Notes),
		),
		container.NewHBox(v.Buttons["clutch"], v.Buttons["offspring"]),
		v.Fertility,
	)
	body := container.NewVSplit(v.Table, clutchForm)
	body.SetOffset(0.52)
	v.Content = container.NewPadded(container.NewBorder(
		container.NewVBox(title, widget.NewSeparator()), form, nil, nil, body))
	v.boot = v.refresh()
	return v
}

func (v *BreedingView) clutchCell(row, col int) string {
	if row < 0 || row >= len(v.clutches) {
		return ""
	}
	clutch := v.clutches[row]
	switch col {
	case 0:
		return clutch.LayDate
	case 1:
		return strconv.Itoa(clutch.Eggs)
	case 2:
		return strconv.Itoa(clutch.Hatched)
	case 3:
		return clutch.HatchDate
	default:
		return ""
	}
}

func (v *BreedingView) cell(row, col int) string {
	if row < 0 || row >= len(v.rows) {
		return ""
	}
	pair := v.rows[row]
	switch col {
	case 0:
		return pair.Season
	case 1:
		return pair.Cock
	case 2:
		return pair.Hen
	case 3:
		if text := v.cat.T("breeding.status." + pair.Status); text != "breeding.status."+pair.Status {
			return text
		}
		return pair.Status
	case 4:
		return pair.Nest
	case 5:
		return pair.StartDate
	default:
		return ""
	}
}

// fitColumns sizes both breeding tables to their current rows.
func (v *BreedingView) fitColumns() {
	fitColumns(v.Table, v.header, len(v.rows), v.cell)
	fitColumns(v.ClutchTable, v.clutchHeader, len(v.clutches), v.clutchCell)
}

// refresh reads every pair and the bird list offered by the form.
func (v *BreedingView) refresh() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		rows, err := service.BreedingPairs(v.dbPath)
		var birds []store.Pigeon
		var report *store.FertilityReport
		if err == nil {
			birds, err = service.Pigeons(v.dbPath, "")
		}
		if err == nil {
			report, err = service.FertilityReport(v.dbPath, "")
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.rows = rows
				v.applyBirds(birds)
				v.showFertility(report)
				v.fitColumns()
				v.Table.Refresh()
				if len(rows) == 0 {
					v.Message.SetText(v.cat.T("breeding.empty"))
				}
			}
			close(done)
		})
	}()
	return done
}

func (v *BreedingView) applyBirds(birds []store.Pigeon) {
	v.birds = birds
	labels := make([]string, 0, len(birds))
	v.birdIDs = make([]string, 0, len(birds))
	for _, bird := range birds {
		labels = append(labels, service.PigeonLabel(bird))
		v.birdIDs = append(v.birdIDs, bird.ID)
	}
	for _, sel := range []*widget.Select{v.Cock, v.Hen} {
		selected := sel.SelectedIndex()
		sel.Options = labels
		sel.Refresh()
		if selected >= 0 && selected < len(labels) {
			sel.SetSelectedIndex(selected)
		}
	}
}

func (v *BreedingView) birdID(sel *widget.Select) string {
	index := sel.SelectedIndex()
	if index < 0 || index >= len(v.birdIDs) {
		return ""
	}
	return v.birdIDs[index]
}

func (v *BreedingView) plan() <-chan struct{} {
	done := make(chan struct{})
	cock, hen := v.birdID(v.Cock), v.birdID(v.Hen)
	if cock == "" || hen == "" {
		v.Message.SetText(v.cat.T("breeding.pair.required"))
		close(done)
		return done
	}
	season := v.Season.Text
	go func() {
		_, err := service.PlanBreedingPair(v.dbPath, season, cock, hen)
		var rows []service.BreedingPairRow
		if err == nil {
			rows, err = service.BreedingPairs(v.dbPath)
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.rows = rows
				v.fitColumns()
				v.Table.Refresh()
				v.Message.SetText(v.cat.Tf("breeding.planned", v.label(cock), v.label(hen)))
			}
			close(done)
		})
	}()
	return done
}

func (v *BreedingView) activate() <-chan struct{} {
	done := make(chan struct{})
	pair := v.selectedID
	if pair == "" {
		v.Message.SetText(v.cat.T("breeding.select.required"))
		close(done)
		return done
	}
	nest, start := v.Nest.Text, v.Start.Text
	go func() {
		err := service.ActivateBreedingPair(v.dbPath, pair, nest, start)
		var rows []service.BreedingPairRow
		if err == nil {
			rows, err = service.BreedingPairs(v.dbPath)
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.rows = rows
				v.fitColumns()
				v.Table.Refresh()
				v.Message.SetText(v.cat.Tf("breeding.activated", nest))
			}
			close(done)
		})
	}()
	return done
}

// loadDetails reads the selected pair's clutches and the current fertility
// summary. A nil pair still refreshes the summary after a pair is removed.
func (v *BreedingView) loadDetails(pairID string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		var clutches []store.Clutch
		var report *store.FertilityReport
		var err error
		if pairID != "" {
			clutches, err = service.Clutches(v.dbPath, pairID)
		}
		if err == nil {
			report, err = service.FertilityReport(v.dbPath, "")
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.clutches = clutches
				v.selectedClutch = ""
				v.fitColumns()
				v.ClutchTable.Refresh()
				v.showFertility(report)
			}
			close(done)
		})
	}()
	return done
}

func (v *BreedingView) showFertility(report *store.FertilityReport) {
	if report == nil {
		v.Fertility.SetText("")
		return
	}
	v.Fertility.SetText(v.cat.Tf("breeding.fertility",
		report.Total.Eggs, report.Total.Hatched, report.Total.HatchRate))
}

// recordClutch stores the clutch form for the selected pair.
func (v *BreedingView) recordClutch() <-chan struct{} {
	done := make(chan struct{})
	if v.selectedID == "" {
		v.Message.SetText(v.cat.T("breeding.select.required"))
		close(done)
		return done
	}
	eggs := 0
	if text := strings.TrimSpace(v.Eggs.Text); text != "" {
		value, err := strconv.Atoi(text)
		if err != nil || value < 0 {
			v.Message.SetText(v.cat.T("breeding.eggs.invalid"))
			close(done)
			return done
		}
		eggs = value
	}
	pairID, lay, notes := v.selectedID, v.Lay.Text, v.Notes.Text
	go func() {
		_, err := service.RecordClutch(v.dbPath, pairID, eggs, lay, notes)
		var clutches []store.Clutch
		var report *store.FertilityReport
		if err == nil {
			clutches, err = service.Clutches(v.dbPath, pairID)
		}
		if err == nil {
			report, err = service.FertilityReport(v.dbPath, "")
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.clutches = clutches
				v.selectedClutch = ""
				v.fitColumns()
				v.ClutchTable.Refresh()
				v.showFertility(report)
				v.Eggs.SetText("")
				v.Lay.SetText("")
				v.Notes.SetText("")
				v.Message.SetText(v.cat.Tf("breeding.clutch.recorded", eggs))
			}
			close(done)
		})
	}()
	return done
}

// registerOffspring hatches the selected clutch with the listed rings.
func (v *BreedingView) registerOffspring() <-chan struct{} {
	done := make(chan struct{})
	if v.selectedClutch == "" {
		v.Message.SetText(v.cat.T("breeding.clutch.required"))
		close(done)
		return done
	}
	rings := make([]string, 0)
	for _, raw := range strings.Split(v.Rings.Text, ",") {
		if ring := strings.TrimSpace(raw); ring != "" {
			rings = append(rings, ring)
		}
	}
	if len(rings) == 0 {
		v.Message.SetText(v.cat.T(store.KeyRingRequired))
		close(done)
		return done
	}
	pairID, clutchID, hatch := v.selectedID, v.selectedClutch, v.Hatch.Text
	go func() {
		chicks, err := service.RegisterOffspring(v.dbPath, clutchID, hatch, rings)
		var clutches []store.Clutch
		var report *store.FertilityReport
		if err == nil {
			clutches, err = service.Clutches(v.dbPath, pairID)
		}
		if err == nil {
			report, err = service.FertilityReport(v.dbPath, "")
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.clutches = clutches
				v.fitColumns()
				v.ClutchTable.Refresh()
				v.showFertility(report)
				v.Hatch.SetText("")
				v.Rings.SetText("")
				v.Message.SetText(v.cat.Tf("breeding.offspring.recorded", len(chicks)))
			}
			close(done)
		})
	}()
	return done
}

func (v *BreedingView) label(id string) string {
	for i, birdID := range v.birdIDs {
		if birdID == id && i < len(v.birds) {
			return service.PigeonLabel(v.birds[i])
		}
	}
	for _, row := range v.rows {
		if row.Cock != "" && row.Hen != "" {
			return row.Cock
		}
	}
	return id
}

func (v *BreedingView) showError(err error) {
	v.Message.SetText(service.ErrorText(v.cat, err))
	dialog.ShowError(errors.New(service.ErrorText(v.cat, err)), v.w)
}
