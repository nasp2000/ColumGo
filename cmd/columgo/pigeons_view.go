// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/platform"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// PigeonActions are the cross-tab actions the shell wires to the pigeon list.
// A nil callback means the entry is not offered, so no menu item is ever dead.
type PigeonActions struct {
	ShowTree func(ring string)
	ShowCOI  func(ring string)
	// Changed runs after a bird mutation so the other tabs reload their bird
	// lists and the tree reloads from the stored parent links.
	Changed func()
}

// PigeonsView lists, filters, adds and edits the stored birds. The table is
// wrapped in cells that open a context menu with the actions for one bird.
type PigeonsView struct {
	Content fyne.CanvasObject
	Table   *widget.Table
	Search  *widget.Entry
	Ring    *widget.Entry
	Name    *widget.Entry
	Sex     *widget.Select
	Loft    *widget.Select
	Sire    *widget.SelectEntry
	Dam     *widget.SelectEntry
	Birth   *widget.Entry
	Colour  *widget.Entry
	Pattern *widget.Entry
	Strain  *widget.Entry
	Notes   *widget.Entry
	Message *widget.Label
	Buttons map[string]*tipButton

	w           fyne.Window
	cat         *i18n.Catalog
	dbPath      string
	actions     PigeonActions
	rows        []store.Pigeon
	parents     []store.Pigeon
	lofts       []store.Loft
	header      []string
	selected    string
	editing     string
	editingBird store.Pigeon
	seq         uint64
	pendingLoft string
	boot        <-chan struct{}

	// Seams used by headless tests for the dialogs that cannot run there.
	photoPicker        func(ring string)
	printer            func(path string) error
	confirmDelete      func(label string) bool
	confirmArchive     func(label string) bool
	confirmClearBackup func(count int) bool
	confirmClearDelete func(count int, backup string) bool
	backupForClear     func(dbPath string) (string, error)
}

func pigeonsTab(w fyne.Window, cat *i18n.Catalog, dbPath string, actions PigeonActions) *PigeonsView {
	v := &PigeonsView{
		w: w, cat: cat, dbPath: dbPath, actions: actions,
		header: []string{
			cat.T("pigeons.column.ring"), cat.T("pigeons.column.name"),
			cat.T("pigeons.column.loft"), cat.T("pigeons.column.sex"),
			cat.T("pigeons.column.year"), cat.T("pigeons.column.status"),
		},
		Buttons: map[string]*tipButton{},
	}
	v.Table = widget.NewTable(
		func() (int, int) { return len(v.rows) + 1, len(v.header) },
		func() fyne.CanvasObject { return &pigeonCell{view: v, row: -1} },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			cell := o.(*pigeonCell)
			cell.view = v
			cell.row = id.Row - 1
			cell.Truncation = fyne.TextTruncateEllipsis
			if id.Row == 0 {
				cell.TextStyle = fyne.TextStyle{Bold: true}
				cell.SetText(v.header[id.Col])
				return
			}
			cell.TextStyle = fyne.TextStyle{}
			cell.SetText(v.cell(id.Row-1, id.Col))
		},
	)
	v.Table.SetRowHeight(0, 34)
	v.autoColumnWidths()
	v.Table.OnSelected = func(id widget.TableCellID) {
		if id.Row > 0 && id.Row <= len(v.rows) {
			v.selected = v.rows[id.Row-1].ID
		}
	}

	v.Search = widget.NewEntry()
	v.Search.SetPlaceHolder(cat.T("pigeons.search"))
	v.Search.OnChanged = func(query string) { v.reload(query) }
	clearSearch := widget.NewButton(cat.T("pigeons.search.clear"), func() {
		v.Search.SetText("")
	})

	v.Ring = widget.NewEntry()
	v.Ring.SetPlaceHolder(cat.T("pigeons.field.ring"))
	v.Name = widget.NewEntry()
	v.Name.SetPlaceHolder(cat.T("pigeons.field.name"))
	v.Sex = widget.NewSelect([]string{
		cat.T("sex.unknown"), cat.T("sex.male"), cat.T("sex.female"),
	}, func(string) {})
	v.Sex.SetSelectedIndex(0)
	v.Loft = widget.NewSelect([]string{}, func(string) {})
	v.Sire = widget.NewSelectEntry([]string{})
	v.Sire.SetPlaceHolder(cat.T("pigeons.parent.hint"))
	v.Dam = widget.NewSelectEntry([]string{})
	v.Dam.SetPlaceHolder(cat.T("pigeons.parent.hint"))
	v.Birth = widget.NewEntry()
	v.Birth.SetPlaceHolder(cat.T("pigeons.field.birth"))
	v.Colour = widget.NewEntry()
	v.Colour.SetPlaceHolder(cat.T("pigeons.field.colour"))
	v.Pattern = widget.NewEntry()
	v.Pattern.SetPlaceHolder(cat.T("pigeons.field.pattern"))
	v.Strain = widget.NewEntry()
	v.Strain.SetPlaceHolder(cat.T("pigeons.field.strain"))
	v.Notes = widget.NewEntry()
	v.Notes.SetPlaceHolder(cat.T("pigeons.field.notes"))
	v.Message = widget.NewLabel("")
	v.Message.Wrapping = fyne.TextWrapWord

	v.Buttons["new"] = newTipButton(cat.T("pigeons.new"), cat.T("tip.pigeons.new"), func() { v.startNew() })
	v.Buttons["loft"] = newTipButton(cat.T("pigeons.loft.new"), cat.T("tip.pigeons.loft"), func() { v.newLoft() })
	v.Buttons["save"] = newTipButton(cat.T("common.save"), cat.T("tip.pigeons.save"), func() { v.save() })
	v.Buttons["menu"] = newTipButton(cat.T("pigeons.actions"), cat.T("tip.pigeons.menu"), func() { v.showSelectedMenu() })
	v.Buttons["clear"] = newTipButton(cat.T("pigeons.clear"), cat.T("tip.pigeons.clear"), func() { v.clearAll() })

	title := widget.NewLabelWithStyle(cat.T("pigeons.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	hint := widget.NewLabel(cat.T("pigeons.menu.hint"))
	hint.Wrapping = fyne.TextWrapWord

	form := container.NewVBox(
		container.NewGridWithColumns(2,
			widget.NewForm(
				widget.NewFormItem(cat.T("pigeons.field.ring"), v.Ring),
				widget.NewFormItem(cat.T("pigeons.field.name"), v.Name),
				widget.NewFormItem(cat.T("pigeons.field.sex"), v.Sex),
				widget.NewFormItem(cat.T("pigeons.field.loft"),
					container.NewBorder(nil, nil, nil, v.Buttons["loft"], v.Loft)),
				widget.NewFormItem(cat.T("pigeons.field.sire"), v.Sire),
				widget.NewFormItem(cat.T("pigeons.field.dam"), v.Dam),
			),
			widget.NewForm(
				widget.NewFormItem(cat.T("pigeons.field.birth"), v.Birth),
				widget.NewFormItem(cat.T("pigeons.field.colour"), v.Colour),
				widget.NewFormItem(cat.T("pigeons.field.pattern"), v.Pattern),
				widget.NewFormItem(cat.T("pigeons.field.strain"), v.Strain),
				widget.NewFormItem(cat.T("pigeons.field.notes"), v.Notes),
			),
		),
		container.NewHBox(v.Buttons["new"], v.Buttons["save"], v.Buttons["menu"], v.Buttons["clear"]),
		v.Message,
	)
	top := container.NewVBox(title, container.NewBorder(nil, nil, nil, clearSearch, v.Search), hint, widget.NewSeparator())
	v.Content = container.NewPadded(container.NewBorder(top, form, nil, nil, v.Table))
	v.boot = v.reload("")
	return v
}

func (v *PigeonsView) cell(row, col int) string {
	if row < 0 || row >= len(v.rows) {
		return ""
	}
	bird := v.rows[row]
	switch col {
	case 0:
		return bird.Ring
	case 1:
		return bird.Name
	case 2:
		for _, loft := range v.lofts {
			if loft.ID == bird.LoftID {
				if loft.Owner != "" {
					return loft.Name + " — " + loft.Owner
				}
				return loft.Name
			}
		}
		return ""
	case 3:
		switch bird.Sex {
		case "M":
			return v.cat.T("sex.male")
		case "F":
			return v.cat.T("sex.female")
		default:
			return v.cat.T("sex.unknown")
		}
	case 4:
		if bird.RingYear == 0 {
			return ""
		}
		return strconv.Itoa(bird.RingYear)
	case 5:
		keys := map[string]string{
			"ativo": "status.active", "reprodutor": "status.breeder",
			"voador": "status.flyer", "vendido": "status.sold",
			"oferecido": "status.offered", "perdido": "status.lost",
			"falecido": "status.dead", "arquivado": "status.archived",
		}
		if key := keys[bird.Status]; key != "" {
			return v.cat.T(key)
		}
		return ""
	default:
		return ""
	}
}

// load reads the filtered birds, every bird for the parent selectors, and the
// lofts offered by the form.
func (v *PigeonsView) load(query string) ([]store.Pigeon, []store.Pigeon, []store.Loft, error) {
	rows, err := service.Pigeons(v.dbPath, query)
	if err != nil {
		return nil, nil, nil, err
	}
	parents := rows
	if query != "" {
		parents, err = service.Pigeons(v.dbPath, "")
		if err != nil {
			return nil, nil, nil, err
		}
	}
	lofts, err := service.Lofts(v.dbPath)
	if err != nil {
		return nil, nil, nil, err
	}
	return rows, parents, lofts, nil
}

func (v *PigeonsView) apply(rows, parents []store.Pigeon, lofts []store.Loft) {
	v.rows = rows
	v.parents = parents
	v.lofts = lofts
	v.refreshParentOptions()
	options := make([]string, 0, len(lofts))
	for _, loft := range lofts {
		line := loft.Name
		if loft.Owner != "" {
			line += " — " + loft.Owner
		}
		options = append(options, line)
	}
	if len(options) == 0 {
		options = []string{v.cat.T("pigeons.loft.default")}
	}
	v.Loft.Options = options
	if v.Loft.SelectedIndex() < 0 {
		v.Loft.SetSelectedIndex(0)
	}
	v.Loft.Refresh()
	if v.pendingLoft != "" {
		v.setLoft(v.pendingLoft)
		v.pendingLoft = ""
	}
	v.autoColumnWidths()
	v.Table.Refresh()
}

// autoColumnWidths sizes columns to content (header + cells) so long names are
// readable while keeping horizontal scroll for wide tables.
func (v *PigeonsView) autoColumnWidths() {
	fitColumns(v.Table, v.header, len(v.rows), v.cell)
}

// newLoft adds a loft/owner directly from the pigeon form, so a bird from
// another fancier never needs a separate management screen.
func (v *PigeonsView) newLoft() {
	name := widget.NewEntry()
	name.SetPlaceHolder(v.cat.T("pigeons.loft.name"))
	owner := widget.NewEntry()
	owner.SetPlaceHolder(v.cat.T("pigeons.loft.owner"))
	d := dialog.NewForm(v.cat.T("pigeons.loft.new"),
		v.cat.T("common.save"), v.cat.T("common.cancel"),
		[]*widget.FormItem{
			widget.NewFormItem(v.cat.T("pigeons.loft.name"), name),
			widget.NewFormItem(v.cat.T("pigeons.loft.owner"), owner),
		}, func(ok bool) {
			if !ok {
				return
			}
			in := store.LoftInput{Name: name.Text, Owner: owner.Text}
			go func() {
				loft, err := service.AddLoft(v.dbPath, in)
				fyne.Do(func() {
					if err != nil {
						v.showError(err)
						return
					}
					v.pendingLoft = loft.ID
					v.reload(v.Search.Text)
				})
			}()
		}, v.w)
	d.Resize(fyne.NewSize(460, 260))
	d.Show()
}

// refreshParentOptions fills both parent dropdowns with every stored bird
// except the one being edited. The field stays editable so a parent that is
// not in the loft can be typed by name; its text survives a table refresh.
func (v *PigeonsView) refreshParentOptions() {
	labels := []string{v.cat.T("pigeons.parent.none")}
	for _, bird := range v.parents {
		if bird.ID == v.editing {
			continue
		}
		labels = append(labels, service.PigeonLabel(bird))
	}
	for _, sel := range []*widget.SelectEntry{v.Sire, v.Dam} {
		sel.SetOptions(labels)
		sel.Refresh()
	}
}

// resolveParent turns the field text into either a linked bird ID or free
// text for a parent that is not stored as a bird.
func (v *PigeonsView) resolveParent(sel *widget.SelectEntry) (id, origin string) {
	if sel == nil {
		return "", ""
	}
	text := strings.TrimSpace(sel.Text)
	if text == "" || text == v.cat.T("pigeons.parent.none") {
		return "", ""
	}
	for _, bird := range v.parents {
		if bird.ID == v.editing {
			continue
		}
		if text == service.PigeonLabel(bird) || strings.EqualFold(text, bird.Ring) {
			return bird.ID, ""
		}
	}
	return "", text
}

func (v *PigeonsView) parentID(sel *widget.SelectEntry) string {
	id, _ := v.resolveParent(sel)
	return id
}

func (v *PigeonsView) setParent(sel *widget.SelectEntry, id, origin string) {
	if id != "" {
		for _, bird := range v.parents {
			if bird.ID == id {
				sel.SetText(service.PigeonLabel(bird))
				return
			}
		}
	}
	sel.SetText(origin)
}

// reload queries the store off the window goroutine and refreshes the table
// only on the window goroutine. Only the newest query may update the table: a
// slower earlier search must not overwrite the text the user is now seeing.
func (v *PigeonsView) reload(query string) <-chan struct{} {
	done := make(chan struct{})
	seq := atomic.AddUint64(&v.seq, 1)
	go func() {
		rows, parents, lofts, err := v.load(query)
		fyne.Do(func() {
			if err == nil && seq == atomic.LoadUint64(&v.seq) {
				v.apply(rows, parents, lofts)
			}
			close(done)
		})
	}()
	return done
}

func (v *PigeonsView) startNew() {
	v.Ring.SetText("")
	v.Name.SetText("")
	v.Sex.SetSelectedIndex(0)
	if len(v.lofts) > 0 {
		v.Loft.SetSelectedIndex(0)
	}
	v.Birth.SetText("")
	v.Colour.SetText("")
	v.Pattern.SetText("")
	v.Strain.SetText("")
	v.Notes.SetText("")
	v.selected = ""
	v.editing = ""
	v.editingBird = store.Pigeon{}
	v.refreshParentOptions()
	v.setParent(v.Sire, "", "")
	v.setParent(v.Dam, "", "")
	v.Message.SetText("")
	v.Ring.Refresh()
	if canvas := fyne.CurrentApp().Driver().CanvasForObject(v.Ring); canvas != nil {
		canvas.Focus(v.Ring)
	}
}

func (v *PigeonsView) editRow(row int) {
	if row < 0 || row >= len(v.rows) {
		v.Message.SetText(v.cat.T("pigeons.select.required"))
		return
	}
	bird := v.rows[row]
	v.editingBird = bird
	v.Ring.SetText(bird.Ring)
	v.Name.SetText(bird.Name)
	v.setSex(bird.Sex)
	v.setLoft(bird.LoftID)
	v.Birth.SetText(bird.BirthDate)
	v.Colour.SetText(bird.Colour)
	v.Pattern.SetText(bird.Pattern)
	v.Strain.SetText(bird.Strain)
	v.Notes.SetText(bird.Notes)
	v.selected = bird.ID
	v.editing = bird.ID
	v.refreshParentOptions()
	v.setParent(v.Sire, bird.SireID, bird.SireOrigin)
	v.setParent(v.Dam, bird.DamID, bird.DamOrigin)
	v.Message.SetText("")
}

func (v *PigeonsView) setSex(code string) {
	switch code {
	case "M":
		v.Sex.SetSelectedIndex(1)
	case "F":
		v.Sex.SetSelectedIndex(2)
	default:
		v.Sex.SetSelectedIndex(0)
	}
}

func (v *PigeonsView) sexCode() string {
	switch v.Sex.SelectedIndex() {
	case 1:
		return "M"
	case 2:
		return "F"
	default:
		return "?"
	}
}

func (v *PigeonsView) setLoft(id string) {
	for i, loft := range v.lofts {
		if loft.ID == id {
			v.Loft.SetSelectedIndex(i)
			return
		}
	}
	v.Loft.SetSelectedIndex(0)
}

func (v *PigeonsView) input() store.PigeonInput {
	sireID, sireOrigin := v.resolveParent(v.Sire)
	damID, damOrigin := v.resolveParent(v.Dam)
	in := store.PigeonInput{
		Ring: v.Ring.Text, Name: v.Name.Text, Sex: v.sexCode(),
		SireID: sireID, SireOrigin: sireOrigin,
		DamID: damID, DamOrigin: damOrigin,
		BirthDate: v.Birth.Text, Colour: v.Colour.Text, Pattern: v.Pattern.Text,
		Strain: v.Strain.Text, Notes: v.Notes.Text,
	}
	if index := v.Loft.SelectedIndex(); index >= 0 && index < len(v.lofts) {
		in.LoftID = v.lofts[index].ID
	}
	return in
}

func (v *PigeonsView) showError(err error) {
	text := service.ErrorText(v.cat, err)
	v.Message.SetText(text)
	dialog.ShowError(errors.New(text), v.w)
}

// save adds a manually entered bird or updates the edited one, then reloads
// the table. A database without lofts gets one default loft on the first
// manual bird, so the first-run screen is never a dead end.
func (v *PigeonsView) save() <-chan struct{} {
	done := make(chan struct{})
	in := v.input()
	editing := v.editing
	query := v.Search.Text
	defaultLoft := v.cat.T("pigeons.loft.default")
	go func() {
		var saved *store.Pigeon
		var err error
		if editing != "" {
			bird := v.editingBird
			if bird.ID != editing {
				err = errors.New("pigeons: edited row vanished")
			} else {
				bird.Ring = in.Ring
				bird.Name = in.Name
				bird.Sex = in.Sex
				bird.SireID = in.SireID
				bird.SireOrigin = in.SireOrigin
				bird.DamID = in.DamID
				bird.DamOrigin = in.DamOrigin
				bird.BirthDate = in.BirthDate
				bird.Colour = in.Colour
				bird.Pattern = in.Pattern
				bird.Strain = in.Strain
				bird.Notes = in.Notes
				if in.LoftID != "" {
					bird.LoftID = in.LoftID
				}
				saved, err = service.UpdatePigeon(v.dbPath, bird)
			}
		} else {
			if in.LoftID == "" {
				loft, loftErr := service.AddLoft(v.dbPath, store.LoftInput{Name: defaultLoft})
				if loftErr != nil {
					err = loftErr
				} else {
					in.LoftID = loft.ID
				}
			}
			if err == nil {
				saved, err = service.AddPigeon(v.dbPath, in)
			}
		}
		var rows, parents []store.Pigeon
		var lofts []store.Loft
		if err == nil {
			rows, parents, lofts, err = v.load(query)
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.apply(rows, parents, lofts)
				v.startNew()
				v.Message.SetText(v.cat.Tf("pigeons.saved", saved.Ring))
				v.notifyChanged()
			}
			close(done)
		})
	}()
	return done
}

func (v *PigeonsView) notifyChanged() {
	if v.actions.Changed != nil {
		v.actions.Changed()
	}
}

// archiveRow keeps the bird and its history but marks it archived.
func (v *PigeonsView) archiveRow(row int) <-chan struct{} {
	done := make(chan struct{})
	if row < 0 || row >= len(v.rows) {
		v.Message.SetText(v.cat.T("pigeons.select.required"))
		close(done)
		return done
	}
	bird := v.rows[row]
	label := service.PigeonLabel(bird)
	if v.confirmArchive != nil {
		if !v.confirmArchive(label) {
			close(done)
			return done
		}
		return v.archivePigeon(bird.Ring)
	}
	message := widget.NewLabel(v.cat.Tf("pigeons.archive.confirm", label))
	message.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomConfirm(
		v.cat.T("pigeons.archive"),
		v.cat.T("pigeons.archive.action"),
		v.cat.T("common.cancel"),
		message,
		func(ok bool) {
			if ok {
				<-v.archivePigeon(bird.Ring)
			} else {
				close(done)
			}
		},
		v.w,
	)
	d.Show()
	return done
}

func (v *PigeonsView) archivePigeon(ring string) <-chan struct{} {
	done := make(chan struct{})
	query := v.Search.Text
	go func() {
		err := service.ArchivePigeon(v.dbPath, ring)
		var rows, parents []store.Pigeon
		var lofts []store.Loft
		if err == nil {
			rows, parents, lofts, err = v.load(query)
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.apply(rows, parents, lofts)
				v.Message.SetText(v.cat.Tf("pigeons.archived", ring))
				v.notifyChanged()
			}
			close(done)
		})
	}()
	return done
}

// menuFor builds the context menu for one stored bird. Tests call it directly
// to exercise every entry without a real pointer device.
func (v *PigeonsView) menuFor(row int) *fyne.Menu {
	if row < 0 || row >= len(v.rows) {
		return fyne.NewMenu("")
	}
	bird := v.rows[row]
	items := []*fyne.MenuItem{
		fyne.NewMenuItem(v.cat.T("pigeons.edit"), func() { v.editRow(row) }),
	}
	if v.actions.ShowTree != nil {
		items = append(items, fyne.NewMenuItem(v.cat.T("pigeons.tree"), func() {
			v.actions.ShowTree(bird.Ring)
		}))
	}
	if v.actions.ShowCOI != nil {
		items = append(items, fyne.NewMenuItem(v.cat.T("pigeons.coi"), func() {
			v.actions.ShowCOI(bird.Ring)
		}))
	}
	items = append(items,
		fyne.NewMenuItem(v.cat.T("pigeons.photo"), func() { v.choosePhoto(bird.Ring) }),
		fyne.NewMenuItem(v.cat.T("pigeons.print"), func() { v.printPedigree(bird.Ring) }),
		fyne.NewMenuItem(v.cat.T("pigeons.archive"), func() { v.archiveRow(row) }),
		fyne.NewMenuItem(v.cat.T("pigeons.delete"), func() { v.deleteRow(row) }),
	)
	return fyne.NewMenu("", items...)
}

// deleteRow removes one bird after confirmation. The store refuses birds
// used by other records; the translated error stays in the message bar.
func (v *PigeonsView) deleteRow(row int) <-chan struct{} {
	done := make(chan struct{})
	if row < 0 || row >= len(v.rows) {
		v.Message.SetText(v.cat.T("pigeons.select.required"))
		close(done)
		return done
	}
	bird := v.rows[row]
	label := service.PigeonLabel(bird)
	if v.confirmDelete != nil {
		if !v.confirmDelete(label) {
			close(done)
			return done
		}
		return v.deletePigeon(bird.ID, bird.Ring)
	}
	message := widget.NewLabel(v.cat.Tf("pigeons.delete.confirm", label))
	message.Wrapping = fyne.TextWrapWord
	dialog.NewCustomConfirm(v.cat.T("pigeons.delete"),
		v.cat.T("pigeons.delete.action"), v.cat.T("common.cancel"), message,
		func(ok bool) {
			if ok {
				v.deletePigeon(bird.ID, bird.Ring)
			}
		}, v.w).Show()
	close(done)
	return done
}

func (v *PigeonsView) deletePigeon(id, ring string) <-chan struct{} {
	done := make(chan struct{})
	query := v.Search.Text
	go func() {
		err := service.DeletePigeon(v.dbPath, ring)
		var rows, parents []store.Pigeon
		var lofts []store.Loft
		if err == nil {
			rows, parents, lofts, err = v.load(query)
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.apply(rows, parents, lofts)
				if v.editing == id {
					v.startNew()
				} else if v.selected == id {
					v.selected = ""
				}
				v.Message.SetText(v.cat.Tf("pigeons.deleted", ring))
				v.notifyChanged()
			}
			close(done)
		})
	}()
	return done
}

// clearAll removes every stored bird behind a double confirmation: first the
// user agrees to write a safety backup, then sees the backup path and accepts
// the deletion. Linked history is never discarded silently: the store rejects
// the clear when any record still points at a bird.
func (v *PigeonsView) clearAll() <-chan struct{} {
	done := make(chan struct{})
	count := len(v.parents)
	if count == 0 {
		v.Message.SetText(v.cat.T("pigeons.clear.empty"))
		close(done)
		return done
	}
	v.askClearBackup(count, func(ok bool) {
		if !ok {
			close(done)
			return
		}
		go func() {
			backupFn := v.backupForClear
			if backupFn == nil {
				backupFn = service.BackupBeforeClear
			}
			backup, err := backupFn(v.dbPath)
			fyne.Do(func() {
				if err != nil {
					v.showError(err)
					close(done)
					return
				}
				v.Message.SetText(v.cat.Tf("pigeons.clear.backup.created", backup))
				v.askClearDelete(count, backup, func(ok bool) {
					if !ok {
						close(done)
						return
					}
					cleared := v.clearPigeons(count)
					go func() {
						<-cleared
						close(done)
					}()
				})
			})
		}()
	})
	return done
}

func (v *PigeonsView) askClearBackup(count int, respond func(bool)) {
	if v.confirmClearBackup != nil {
		respond(v.confirmClearBackup(count))
		return
	}
	message := widget.NewLabel(v.cat.Tf("pigeons.clear.backup.confirm", count))
	message.Wrapping = fyne.TextWrapWord
	dialog.NewCustomConfirm(v.cat.T("pigeons.clear.backup"),
		v.cat.T("pigeons.clear.backup.action"), v.cat.T("common.cancel"), message,
		respond, v.w).Show()
}

func (v *PigeonsView) askClearDelete(count int, backup string, respond func(bool)) {
	if v.confirmClearDelete != nil {
		respond(v.confirmClearDelete(count, backup))
		return
	}
	message := widget.NewLabel(v.cat.Tf("pigeons.clear.confirm.backup", backup, count))
	message.Wrapping = fyne.TextWrapWord
	dialog.NewCustomConfirm(v.cat.T("pigeons.clear"),
		v.cat.T("pigeons.clear.action"), v.cat.T("common.cancel"), message,
		respond, v.w).Show()
}

func (v *PigeonsView) clearPigeons(count int) <-chan struct{} {
	done := make(chan struct{})
	query := v.Search.Text
	go func() {
		err := service.DeleteAllPigeons(v.dbPath)
		var rows, parents []store.Pigeon
		var lofts []store.Loft
		if err == nil {
			rows, parents, lofts, err = v.load(query)
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.apply(rows, parents, lofts)
				v.startNew()
				v.Message.SetText(v.cat.Tf("pigeons.cleared", count))
				v.notifyChanged()
			}
			close(done)
		})
	}()
	return done
}

func (v *PigeonsView) showSelectedMenu() {
	row := -1
	for i := range v.rows {
		if v.rows[i].ID == v.selected {
			row = i
			break
		}
	}
	if row < 0 {
		v.Message.SetText(v.cat.T("pigeons.select.required"))
		return
	}
	canvas := fyne.CurrentApp().Driver().CanvasForObject(v.Table)
	if canvas == nil {
		return
	}
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(v.Table)
	widget.ShowPopUpMenuAtPosition(v.menuFor(row), canvas, pos.Add(fyne.NewPos(0, 40)))
}

func (v *PigeonsView) showMenu(row int, pos fyne.Position) {
	canvas := fyne.CurrentApp().Driver().CanvasForObject(v.Table)
	if canvas == nil {
		return
	}
	v.selected = v.rows[row].ID
	widget.ShowPopUpMenuAtPosition(v.menuFor(row), canvas, pos)
}

// choosePhoto asks for an image for the bird. The import seam keeps the
// dialog out of the headless test path.
func (v *PigeonsView) choosePhoto(ring string) {
	if v.photoPicker != nil {
		v.photoPicker(ring)
		return
	}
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
		fyne.Do(func() {
			im := canvas.NewImageFromResource(fyne.NewStaticResource(filepath.Base(path), data))
			im.FillMode = canvas.ImageFillContain
			im.SetMinSize(fyne.NewSize(200, 200))
			content := container.NewVBox(im, widget.NewLabel(v.cat.T("pedigree.photo.preview.prompt")))
			dialog.ShowCustomConfirm(
				v.cat.T("pedigree.photo.preview.title"),
				v.cat.T("common.save"),
				v.cat.T("common.cancel"),
				content,
				func(ok bool) {
					if ok {
						v.importPhoto(ring, path, data)
					}
				},
				v.w,
			)
		})
	}, v.w)
	resizeFileDialog(open)
	open.Show()
}

func (v *PigeonsView) importPhoto(ring, path string, data []byte) <-chan photoOutcome {
	done := make(chan photoOutcome, 1)
	go func() {
		outcome := photoOutcome{}
		outcome.imported, outcome.err = service.ImportPigeonPhoto(
			v.dbPath, ring, filepath.Base(path), data)
		fyne.Do(func() {
			if outcome.err != nil {
				v.showError(outcome.err)
			} else {
				v.Message.SetText(v.cat.Tf("pigeons.photo.imported",
					outcome.imported.Attachment.OriginalName, outcome.imported.Width,
					outcome.imported.Height))
				v.notifyChanged()
			}
			done <- outcome
			close(done)
		})
	}()
	return done
}

// printPedigree renders the bird's pedigree and sends it to the platform
// printer. The printer seam lets tests observe the exported path.
func (v *PigeonsView) printPedigree(ring string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		out, err := pdfPath(v.cat, v.dbPath, ring, 4)
		if err == nil {
			printer := v.printer
			if printer == nil {
				printer = platform.Print
			}
			err = printer(out)
		}
		fyne.Do(func() {
			if err != nil {
				text := v.cat.Tf("document.print.failed", out, err)
				v.Message.SetText(text)
				dialog.ShowError(errors.New(text), v.w)
			} else {
				v.Message.SetText(v.cat.Tf("pigeons.printed", out))
			}
			close(done)
		})
	}()
	return done
}

// pigeonCell is a text cell that also reacts to the secondary mouse button.
// Fyne's Table only reports primary selection, so the cell owns the context
// menu without changing the table behaviour.
type pigeonCell struct {
	widget.Label
	view *PigeonsView
	row  int
}

func (c *pigeonCell) SecondaryTapped(ev *fyne.PointEvent) {
	if c.view == nil || c.row < 0 || c.row >= len(c.view.rows) {
		return
	}
	c.view.showMenu(c.row, ev.AbsolutePosition)
}

// MouseDown makes the row itself the mouse target. Some table wrappers keep
// the secondary click for themselves, so handling it here is the reliable
// path; a primary press still selects the row.
func (c *pigeonCell) MouseDown(ev *desktop.MouseEvent) {
	if c.view == nil || c.row < 0 || c.row >= len(c.view.rows) {
		return
	}
	if ev.Button == desktop.MouseButtonSecondary {
		c.view.showMenu(c.row, ev.AbsolutePosition)
		return
	}
	c.view.Table.Select(widget.TableCellID{Row: c.row + 1, Col: 0})
}

func (c *pigeonCell) MouseUp(*desktop.MouseEvent) {}
