// SPDX-License-Identifier: MIT

package main

import (
	"errors"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// LoftsView lists every stored loft and edits it through the real store.
type LoftsView struct {
	Content fyne.CanvasObject
	Table   *widget.Table
	Name    *widget.Entry
	Owner   *widget.Entry
	Country *widget.Entry
	Phone   *widget.Entry
	Email   *widget.Entry
	Address *widget.Entry
	Notes   *widget.Entry
	Message *widget.Label
	Buttons map[string]*widget.Button

	w          fyne.Window
	cat        *i18n.Catalog
	dbPath     string
	rows       []store.Loft
	header     []string
	selectedID string
	editingID  string

	confirmDelete func(name string) bool
}

func loftsTab(w fyne.Window, cat *i18n.Catalog, dbPath string) *LoftsView {
	v := &LoftsView{
		w: w, cat: cat, dbPath: dbPath,
		header: []string{
			cat.T("lofts.column.name"), cat.T("lofts.column.owner"),
			cat.T("lofts.column.country"), cat.T("lofts.column.phone"),
			cat.T("lofts.column.email"), cat.T("lofts.column.address"),
		},
		Buttons: map[string]*widget.Button{},
	}
	v.Name = widget.NewEntry()
	v.Owner = widget.NewEntry()
	v.Country = widget.NewEntry()
	v.Phone = widget.NewEntry()
	v.Email = widget.NewEntry()
	v.Address = widget.NewEntry()
	v.Notes = widget.NewEntry()
	v.Name.SetPlaceHolder(cat.T("lofts.field.name"))
	v.Owner.SetPlaceHolder(cat.T("lofts.field.owner"))
	v.Country.SetPlaceHolder(cat.T("lofts.field.country"))
	v.Phone.SetPlaceHolder(cat.T("lofts.field.phone"))
	v.Email.SetPlaceHolder(cat.T("lofts.field.email"))
	v.Address.SetPlaceHolder(cat.T("lofts.field.address"))
	v.Notes.SetPlaceHolder(cat.T("lofts.field.notes"))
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
	v.Table.SetColumnWidth(0, 150)
	v.Table.SetColumnWidth(1, 150)
	v.Table.SetColumnWidth(2, 100)
	v.Table.SetColumnWidth(3, 130)
	v.Table.SetColumnWidth(4, 190)
	v.Table.SetColumnWidth(5, 230)
	v.Table.SetRowHeight(0, 34)
	v.Table.OnSelected = func(id widget.TableCellID) {
		if id.Row > 0 && id.Row <= len(v.rows) {
			v.selectedID = v.rows[id.Row-1].ID
		}
	}

	v.Buttons["new"] = widget.NewButton(cat.T("lofts.new"), func() { v.clearForm() })
	v.Buttons["edit"] = widget.NewButton(cat.T("lofts.edit"), func() { v.editSelected() })
	v.Buttons["save"] = widget.NewButton(cat.T("lofts.save"), func() { v.save() })
	v.Buttons["remove"] = widget.NewButton(cat.T("lofts.remove"), func() { v.removeSelected() })

	title := widget.NewLabelWithStyle(cat.T("lofts.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	form := container.NewVBox(
		widget.NewForm(
			widget.NewFormItem(cat.T("lofts.field.name"), v.Name),
			widget.NewFormItem(cat.T("lofts.field.owner"), v.Owner),
			widget.NewFormItem(cat.T("lofts.field.country"), v.Country),
			widget.NewFormItem(cat.T("lofts.field.phone"), v.Phone),
			widget.NewFormItem(cat.T("lofts.field.email"), v.Email),
			widget.NewFormItem(cat.T("lofts.field.address"), v.Address),
			widget.NewFormItem(cat.T("lofts.field.notes"), v.Notes),
		),
		container.NewHBox(v.Buttons["new"], v.Buttons["edit"], v.Buttons["save"], v.Buttons["remove"]),
		v.Message,
	)
	v.Content = container.NewPadded(container.NewBorder(
		container.NewVBox(title, widget.NewSeparator()), form, nil, nil, v.Table))
	v.refresh()
	return v
}

func (v *LoftsView) cell(row, col int) string {
	if row < 0 || row >= len(v.rows) {
		return ""
	}
	loft := v.rows[row]
	switch col {
	case 0:
		return loft.Name
	case 1:
		return loft.Owner
	case 2:
		return loft.Country
	case 3:
		return loft.Phone
	case 4:
		return loft.Email
	case 5:
		return loft.Address
	default:
		return ""
	}
}

func (v *LoftsView) refresh() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		rows, err := service.Lofts(v.dbPath)
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.rows = rows
				v.Table.Refresh()
			}
			close(done)
		})
	}()
	return done
}

func (v *LoftsView) clearForm() {
	v.Name.SetText("")
	v.Owner.SetText("")
	v.Country.SetText("")
	v.Phone.SetText("")
	v.Email.SetText("")
	v.Address.SetText("")
	v.Notes.SetText("")
	v.selectedID = ""
	v.editingID = ""
	v.Message.SetText("")
}

func (v *LoftsView) selected() *store.Loft {
	for i := range v.rows {
		if v.rows[i].ID == v.selectedID {
			return &v.rows[i]
		}
	}
	return nil
}

func (v *LoftsView) editSelected() {
	loft := v.selected()
	if loft == nil {
		v.Message.SetText(v.cat.T("lofts.select.required"))
		return
	}
	v.Name.SetText(loft.Name)
	v.Owner.SetText(loft.Owner)
	v.Country.SetText(loft.Country)
	v.Phone.SetText(loft.Phone)
	v.Email.SetText(loft.Email)
	v.Address.SetText(loft.Address)
	v.Notes.SetText(loft.Notes)
	v.editingID = loft.ID
	v.Message.SetText("")
}

func (v *LoftsView) input() store.LoftInput {
	return store.LoftInput{
		Name: v.Name.Text, Owner: v.Owner.Text, Country: v.Country.Text,
		Phone: v.Phone.Text, Email: v.Email.Text, Address: v.Address.Text,
		Notes: v.Notes.Text,
	}
}

func (v *LoftsView) save() <-chan struct{} {
	done := make(chan struct{})
	in := v.input()
	editing := v.editingID
	go func() {
		var err error
		if editing == "" {
			_, err = service.AddLoft(v.dbPath, in)
		} else {
			err = service.UpdateLoft(v.dbPath, editing, in)
		}
		var rows []store.Loft
		if err == nil {
			rows, err = service.Lofts(v.dbPath)
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.rows = rows
				v.Table.Refresh()
				v.clearForm()
				v.Message.SetText(v.cat.Tf("lofts.saved", in.Name))
			}
			close(done)
		})
	}()
	return done
}

func (v *LoftsView) removeSelected() <-chan struct{} {
	done := make(chan struct{})
	loft := v.selected()
	if loft == nil {
		v.Message.SetText(v.cat.T("lofts.select.required"))
		close(done)
		return done
	}
	if v.confirmDelete != nil {
		if !v.confirmDelete(loft.Name) {
			close(done)
			return done
		}
		return v.deleteLoft(loft.ID, loft.Name)
	}
	message := widget.NewLabel(v.cat.Tf("lofts.remove.confirm", loft.Name))
	message.Wrapping = fyne.TextWrapWord
	dialog.NewCustomConfirm(v.cat.T("lofts.remove"),
		v.cat.T("lofts.remove.action"), v.cat.T("common.cancel"), message,
		func(ok bool) {
			if ok {
				v.deleteLoft(loft.ID, loft.Name)
			}
		}, v.w).Show()
	close(done)
	return done
}

func (v *LoftsView) deleteLoft(id, name string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		err := service.DeleteLoft(v.dbPath, id)
		var rows []store.Loft
		if err == nil {
			rows, err = service.Lofts(v.dbPath)
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.rows = rows
				v.Table.Refresh()
				v.clearForm()
				v.Message.SetText(v.cat.Tf("lofts.removed", name))
			}
			close(done)
		})
	}()
	return done
}

func (v *LoftsView) showError(err error) {
	v.Message.SetText(service.ErrorText(v.cat, err))
	dialog.ShowError(errors.New(service.ErrorText(v.cat, err)), v.w)
}
