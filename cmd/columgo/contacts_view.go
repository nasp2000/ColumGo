// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"io"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// ContactsView lists the stored address book and edits it through the real
// store. Widgets are exported so headless tests can assert the rendered rows.
type ContactsView struct {
	Content fyne.CanvasObject
	Table   *widget.Table
	Name    *widget.Entry
	Role    *widget.Entry
	Team    *widget.Entry
	Phone   *widget.Entry
	Email   *widget.Entry
	Address *widget.Entry
	Notes   *widget.Entry
	Loft    *widget.Select
	Photo   *canvas.Image
	Search  *widget.Entry
	Message *widget.Label
	Buttons map[string]*tipButton

	w          fyne.Window
	cat        *i18n.Catalog
	dbPath     string
	all        []store.Contact
	rows       []store.Contact
	lofts      []store.Loft
	header     []string
	selectedID string
	editingID  string

	// photoPicker is the headless seam for the file dialog.
	photoPicker func(contactID string)
	// confirmDelete is the headless seam for the removal confirmation.
	confirmDelete func(name string) bool
	boot          <-chan struct{}
}

func contactsTab(w fyne.Window, cat *i18n.Catalog, dbPath string) *ContactsView {
	v := &ContactsView{
		w: w, cat: cat, dbPath: dbPath,
		header: []string{
			cat.T("contacts.column.name"), cat.T("contacts.column.role"),
			cat.T("contacts.column.team"), cat.T("contacts.column.phone"),
			cat.T("contacts.column.email"), cat.T("contacts.column.loft"),
			cat.T("contacts.column.photo"),
		},
		Buttons: map[string]*tipButton{},
	}
	v.Name = widget.NewEntry()
	v.Role = widget.NewEntry()
	v.Team = widget.NewEntry()
	v.Phone = widget.NewEntry()
	v.Email = widget.NewEntry()
	v.Address = widget.NewEntry()
	v.Notes = widget.NewEntry()
	v.Name.SetPlaceHolder(cat.T("contacts.field.name"))
	v.Role.SetPlaceHolder(cat.T("contacts.field.role"))
	v.Team.SetPlaceHolder(cat.T("contacts.field.team"))
	v.Phone.SetPlaceHolder(cat.T("contacts.field.phone"))
	v.Email.SetPlaceHolder(cat.T("contacts.field.email"))
	v.Address.SetPlaceHolder(cat.T("contacts.field.address"))
	v.Notes.SetPlaceHolder(cat.T("contacts.field.notes"))
	v.Loft = widget.NewSelect([]string{cat.T("contacts.no.loft")}, func(string) {})
	v.Photo = canvas.NewImageFromImage(nil)
	v.Photo.FillMode = canvas.ImageFillContain
	v.Photo.SetMinSize(fyne.NewSize(140, 140))
	v.Search = widget.NewEntry()
	v.Search.SetPlaceHolder(cat.T("contacts.search"))
	v.Search.OnChanged = func(string) { v.applyFilter() }
	v.Message = widget.NewLabel("")
	v.Message.Wrapping = fyne.TextWrapWord

	v.Table = widget.NewTable(
		func() (int, int) { return len(v.rows) + 1, len(v.header) },
		func() fyne.CanvasObject { return &contactCell{view: v, row: -1} },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			cell := o.(*contactCell)
			cell.view = v
			cell.row = id.Row - 1
			if id.Row == 0 {
				cell.TextStyle = fyne.TextStyle{Bold: true}
				cell.SetText(v.header[id.Col])
				return
			}
			cell.TextStyle = fyne.TextStyle{}
			cell.Truncation = fyne.TextTruncateEllipsis
			cell.SetText(v.cell(id.Row-1, id.Col))
		},
	)
	v.Table.SetColumnWidth(0, 170)
	v.Table.SetColumnWidth(1, 120)
	v.Table.SetColumnWidth(2, 140)
	v.Table.SetColumnWidth(3, 160)
	v.Table.SetColumnWidth(4, 220)
	v.Table.SetColumnWidth(5, 150)
	v.Table.SetColumnWidth(6, 60)
	v.Table.SetRowHeight(0, 34)
	v.Table.OnSelected = func(id widget.TableCellID) {
		if id.Row > 0 && id.Row <= len(v.rows) {
			v.selectedID = v.rows[id.Row-1].ID
			v.showPhoto(v.selectedID)
		}
	}

	v.Buttons["new"] = newTipButton(cat.T("contacts.new"), cat.T("tip.contacts.new"), func() { v.clearForm() })
	v.Buttons["edit"] = newTipButton(cat.T("contacts.edit"), cat.T("tip.contacts.edit"), func() { v.editSelected() })
	v.Buttons["save"] = newTipButton(cat.T("contacts.save"), cat.T("tip.contacts.save"), func() { v.save() })
	v.Buttons["remove"] = newTipButton(cat.T("contacts.remove"), cat.T("tip.contacts.remove"), func() { v.removeSelected() })
	v.Buttons["photo"] = newTipButton(cat.T("contacts.photo.import"), cat.T("tip.contacts.photo"), func() { v.choosePhoto() })

	title := widget.NewLabelWithStyle(cat.T("contacts.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	form := container.NewVBox(
		widget.NewForm(
			widget.NewFormItem(cat.T("contacts.field.name"), v.Name),
			widget.NewFormItem(cat.T("contacts.field.role"), v.Role),
			widget.NewFormItem(cat.T("contacts.field.team"), v.Team),
			widget.NewFormItem(cat.T("contacts.field.phone"), v.Phone),
			widget.NewFormItem(cat.T("contacts.field.email"), v.Email),
			widget.NewFormItem(cat.T("contacts.field.loft"), v.Loft),
			widget.NewFormItem(cat.T("contacts.field.address"), v.Address),
			widget.NewFormItem(cat.T("contacts.field.notes"), v.Notes),
		),
		container.NewHBox(v.Buttons["new"], v.Buttons["edit"], v.Buttons["save"],
			v.Buttons["remove"], v.Buttons["photo"]),
		v.Message,
	)
	top := container.NewVBox(title, v.Search, widget.NewSeparator())
	editor := container.NewVScroll(container.NewBorder(nil, nil, nil, v.Photo, form))
	editor.SetMinSize(fyne.NewSize(0, 220))
	body := container.NewVSplit(v.Table, editor)
	body.SetOffset(0.55)
	v.Content = container.NewPadded(container.NewBorder(top, nil, nil, nil, body))
	v.boot = v.refresh()
	return v
}

func (v *ContactsView) cell(row, col int) string {
	if row < 0 || row >= len(v.rows) {
		return ""
	}
	contact := v.rows[row]
	switch col {
	case 0:
		return contact.Name
	case 1:
		return contact.Role
	case 2:
		return contact.Team
	case 3:
		return contact.Phone
	case 4:
		return contact.Email
	case 5:
		if contact.Entity != "loft" {
			return ""
		}
		for _, loft := range v.lofts {
			if loft.ID == contact.EntityID {
				return loft.Name
			}
		}
		return ""
	case 6:
		if contact.PhotoID != "" {
			return "✓"
		}
		return ""
	default:
		return ""
	}
}

// load reads contacts and lofts off the window goroutine. Photos are decoded
// only for the selected contact, so a large address book does not keep every
// image in memory.
func (v *ContactsView) load() ([]store.Contact, []store.Loft, error) {
	rows, err := service.Contacts(v.dbPath)
	if err != nil {
		return nil, nil, err
	}
	lofts, err := service.Lofts(v.dbPath)
	if err != nil {
		return nil, nil, err
	}
	return rows, lofts, nil
}

func (v *ContactsView) apply(rows []store.Contact, lofts []store.Loft) {
	v.all = rows
	v.lofts = lofts
	options := []string{v.cat.T("contacts.no.loft")}
	for _, loft := range lofts {
		options = append(options, loft.Name)
	}
	v.Loft.Options = options
	v.Loft.Refresh()
	v.applyFilter()
	v.showPhoto(v.selectedID)
}

// applyFilter narrows the table to the typed text, matching any displayed
// field of the contact.
func (v *ContactsView) applyFilter() {
	query := strings.ToLower(strings.TrimSpace(v.Search.Text))
	v.rows = v.rows[:0]
	for _, contact := range v.all {
		haystack := strings.ToLower(strings.Join([]string{
			contact.Name, contact.Role, contact.Team, contact.Phone, contact.Email,
		}, " "))
		if query == "" || strings.Contains(haystack, query) {
			v.rows = append(v.rows, contact)
		}
	}
	fitColumns(v.Table, v.header, len(v.rows), v.cell)
	v.Table.Refresh()
}

// showPhoto puts the selected fancier's stored photo beside the form. A
// contact without a photo simply leaves the preview blank.
func (v *ContactsView) showPhoto(contactID string) {
	v.Photo.Image = nil
	for _, contact := range v.all {
		if contact.ID == contactID && contact.PhotoID != "" {
			v.Photo.Image = service.PhotoImageByID(v.dbPath, contact.PhotoID)
			break
		}
	}
	v.Photo.Refresh()
}

// refresh reloads the table and the loft selector and closes the channel after
// the widgets show the result.
func (v *ContactsView) refresh() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		rows, lofts, err := v.load()
		fyne.Do(func() {
			if err == nil {
				v.apply(rows, lofts)
			}
			close(done)
		})
	}()
	return done
}

func (v *ContactsView) clearForm() {
	v.Name.SetText("")
	v.Role.SetText("")
	v.Team.SetText("")
	v.Phone.SetText("")
	v.Email.SetText("")
	v.Address.SetText("")
	v.Notes.SetText("")
	v.Loft.SetSelectedIndex(0)
	v.selectedID = ""
	v.editingID = ""
	v.Message.SetText("")
	v.showPhoto("")
}

func (v *ContactsView) selected() *store.Contact {
	for i := range v.rows {
		if v.rows[i].ID == v.selectedID {
			return &v.rows[i]
		}
	}
	return nil
}

func (v *ContactsView) editSelected() {
	contact := v.selected()
	if contact == nil {
		v.Message.SetText(v.cat.T("contacts.select.required"))
		return
	}
	v.Name.SetText(contact.Name)
	v.Role.SetText(contact.Role)
	v.Team.SetText(contact.Team)
	v.Phone.SetText(contact.Phone)
	v.Email.SetText(contact.Email)
	v.Address.SetText(contact.Address)
	v.Notes.SetText(contact.Notes)
	index := 0
	if contact.Entity == "loft" {
		for i, loft := range v.lofts {
			if loft.ID == contact.EntityID {
				index = i + 1
			}
		}
	}
	v.Loft.SetSelectedIndex(index)
	v.editingID = contact.ID
	v.Message.SetText("")
}

func (v *ContactsView) input() store.ContactInput {
	in := store.ContactInput{
		Name: v.Name.Text, Role: v.Role.Text, Team: v.Team.Text, Phone: v.Phone.Text,
		Email: v.Email.Text, Address: v.Address.Text, Notes: v.Notes.Text,
	}
	if index := v.Loft.SelectedIndex(); index > 0 && index <= len(v.lofts) {
		in.Entity = "loft"
		in.EntityID = v.lofts[index-1].ID
	}
	return in
}

func (v *ContactsView) showError(err error) {
	v.Message.SetText(service.ErrorText(v.cat, err))
	dialog.ShowError(errors.New(service.ErrorText(v.cat, err)), v.w)
}

// save adds a new contact or replaces the edited one, then reloads the table.
func (v *ContactsView) save() <-chan struct{} {
	done := make(chan struct{})
	in := v.input()
	editing := v.editingID
	go func() {
		var err error
		if editing != "" {
			err = service.UpdateContact(v.dbPath, editing, in)
		} else {
			_, err = service.AddContact(v.dbPath, in)
		}
		var rows []store.Contact
		var lofts []store.Loft
		if err == nil {
			rows, lofts, err = v.load()
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.apply(rows, lofts)
				v.clearForm()
				v.Message.SetText(v.cat.Tf("contacts.saved", in.Name))
			}
			close(done)
		})
	}()
	return done
}

// removeSelected deletes the selected contact after checking it is referenced
// nowhere; the store refuses to delete history-bearing rows.
func (v *ContactsView) removeSelected() <-chan struct{} {
	done := make(chan struct{})
	id := v.selectedID
	if id == "" {
		v.Message.SetText(v.cat.T("contacts.select.required"))
		close(done)
		return done
	}
	name := ""
	for _, row := range v.rows {
		if row.ID == id {
			name = row.Name
		}
	}
	if v.confirmDelete != nil {
		if !v.confirmDelete(name) {
			close(done)
			return done
		}
		return v.deleteContact(id)
	}
	message := widget.NewLabel(v.cat.Tf("contacts.remove.confirm", name))
	message.Wrapping = fyne.TextWrapWord
	dialog.NewCustomConfirm(v.cat.T("contacts.remove"),
		v.cat.T("contacts.remove.action"), v.cat.T("common.cancel"), message,
		func(ok bool) {
			if ok {
				v.deleteContact(id)
			}
		}, v.w).Show()
	close(done)
	return done
}

func (v *ContactsView) deleteContact(id string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		name := ""
		for _, row := range v.rows {
			if row.ID == id {
				name = row.Name
			}
		}
		err := service.DeleteContact(v.dbPath, id)
		var rows []store.Contact
		var lofts []store.Loft
		if err == nil {
			rows, lofts, err = v.load()
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.apply(rows, lofts)
				v.clearForm()
				v.Message.SetText(v.cat.Tf("contacts.removed", name))
			}
			close(done)
		})
	}()
	return done
}

func (v *ContactsView) showMenu(row int, pos fyne.Position) {
	if row < 0 || row >= len(v.rows) {
		return
	}
	c := fyne.CurrentApp().Driver().CanvasForObject(v.Table)
	if c == nil {
		return
	}
	v.selectRow(row)
	widget.ShowPopUpMenuAtPosition(v.menuFor(row), c, pos)
}

func (v *ContactsView) selectRow(row int) {
	if row < 0 || row >= len(v.rows) {
		return
	}
	v.selectedID = v.rows[row].ID
	v.showPhoto(v.selectedID)
}

func (v *ContactsView) menuFor(row int) *fyne.Menu {
	if row < 0 || row >= len(v.rows) {
		return fyne.NewMenu("")
	}
	contact := v.rows[row]
	return fyne.NewMenu("",
		fyne.NewMenuItem(v.cat.T("contacts.edit"), func() {
			v.selectedID = contact.ID
			v.showPhoto(contact.ID)
			v.editSelected()
		}),
		fyne.NewMenuItem(v.cat.T("contacts.photo.import"), func() {
			v.selectedID = contact.ID
			v.showPhoto(contact.ID)
			v.choosePhoto()
		}),
		fyne.NewMenuItem(v.cat.T("contacts.remove"), func() {
			v.selectedID = contact.ID
			v.showPhoto(contact.ID)
			v.removeSelected()
		}),
	)
}

// contactCell is a text cell that also reacts to the secondary mouse button.
// Fyne's Table only reports primary selection, so the cell owns the context
// menu without changing the table behaviour.
type contactCell struct {
	widget.Label
	view *ContactsView
	row  int
}

func (c *contactCell) SecondaryTapped(ev *fyne.PointEvent) {
	if c.view == nil || c.row < 0 || c.row >= len(c.view.rows) {
		return
	}
	c.view.showMenu(c.row, ev.AbsolutePosition)
}

func (c *contactCell) MouseDown(ev *desktop.MouseEvent) {
	if c.view == nil || c.row < 0 || c.row >= len(c.view.rows) {
		return
	}
	if ev.Button == desktop.MouseButtonSecondary {
		c.view.showMenu(c.row, ev.AbsolutePosition)
		return
	}
	c.view.Table.Select(widget.TableCellID{Row: c.row + 1, Col: 0})
}

func (c *contactCell) MouseUp(*desktop.MouseEvent) {}

// choosePhoto asks for an image for the selected contact. The import seam
// keeps the file dialog out of the headless test path.
func (v *ContactsView) choosePhoto() {
	if v.selectedID == "" {
		v.Message.SetText(v.cat.T("contacts.photo.required"))
		return
	}
	if v.photoPicker != nil {
		v.photoPicker(v.selectedID)
		return
	}
	id := v.selectedID
	open := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil || reader == nil {
			return
		}
		path := reader.URI().Path()
		data, readErr := io.ReadAll(io.LimitReader(reader, store.MaxAttachmentBytes+1))
		_ = reader.Close()
		if readErr != nil {
			v.showError(readErr)
			return
		}
		v.importPhoto(id, path, data)
	}, v.w)
	resizeFileDialog(open)
	open.Show()
}

// importPhoto stores a contact photo, then reloads the table so the photo
// column reflects the new attachment.
func (v *ContactsView) importPhoto(contactID, path string, data []byte) <-chan photoOutcome {
	done := make(chan photoOutcome, 1)
	go func() {
		outcome := photoOutcome{}
		outcome.imported, outcome.err = service.ImportContactPhoto(
			v.dbPath, contactID, filepath.Base(path), data)
		var rows []store.Contact
		var lofts []store.Loft
		if outcome.err == nil {
			rows, lofts, outcome.err = v.load()
		}
		fyne.Do(func() {
			if outcome.err != nil {
				v.showError(outcome.err)
			} else {
				v.apply(rows, lofts)
				v.Message.SetText(v.cat.Tf("contacts.photo.imported",
					outcome.imported.Attachment.OriginalName, outcome.imported.Width,
					outcome.imported.Height))
			}
			done <- outcome
			close(done)
		})
	}()
	return done
}
