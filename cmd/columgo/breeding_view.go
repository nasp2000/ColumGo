// SPDX-License-Identifier: MIT

package main

import (
	"errors"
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
	Content fyne.CanvasObject
	Table   *widget.Table
	Season  *widget.Entry
	Cock    *widget.Select
	Hen     *widget.Select
	Nest    *widget.Entry
	Start   *widget.Entry
	Message *widget.Label
	Buttons map[string]*widget.Button

	w          fyne.Window
	cat        *i18n.Catalog
	dbPath     string
	rows       []service.BreedingPairRow
	birds      []store.Pigeon
	birdIDs    []string
	header     []string
	selectedID string
}

func breedingTab(w fyne.Window, cat *i18n.Catalog, dbPath string) *BreedingView {
	v := &BreedingView{
		w: w, cat: cat, dbPath: dbPath,
		header: []string{
			cat.T("breeding.column.season"), cat.T("breeding.column.cock"),
			cat.T("breeding.column.hen"), cat.T("breeding.column.status"),
			cat.T("breeding.column.nest"), cat.T("breeding.column.start"),
		},
		Buttons: map[string]*widget.Button{},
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
	v.Message = widget.NewLabel("")
	v.Message.Wrapping = fyne.TextWrapWord

	v.Table = widget.NewTable(
		func() (int, int) { return len(v.rows) + 1, len(v.header) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			label := o.(*widget.Label)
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
		}
	}

	v.Buttons["plan"] = widget.NewButton(cat.T("breeding.plan"), func() { v.plan() })
	v.Buttons["activate"] = widget.NewButton(cat.T("breeding.activate"), func() { v.activate() })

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
	v.Content = container.NewPadded(container.NewBorder(
		container.NewVBox(title, widget.NewSeparator()), form, nil, nil, v.Table))
	v.refresh()
	return v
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

// refresh reads every pair and the bird list offered by the form.
func (v *BreedingView) refresh() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		rows, err := service.BreedingPairs(v.dbPath)
		var birds []store.Pigeon
		if err == nil {
			birds, err = service.Pigeons(v.dbPath, "")
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.rows = rows
				v.applyBirds(birds)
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
				v.Table.Refresh()
				v.Message.SetText(v.cat.Tf("breeding.activated", nest))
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
