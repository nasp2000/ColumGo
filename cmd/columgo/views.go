// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/platform"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// DashboardActions is the page each card opens. A nil callback leaves the
// card informative, so the dashboard never offers a dead click.
type DashboardActions struct {
	Pigeons   func()
	Pairs     func()
	Contacts  func()
	NewPigeon func()
}

// dashboardCard makes a card clickable without changing its appearance.
type dashboardCard struct {
	*widget.Card
	action func()
}

func (c *dashboardCard) Tapped(*fyne.PointEvent) {
	if c.action != nil {
		c.action()
	}
}

// DashboardView exposes its labels so tests can assert the stored counters
// and the names of the lofts and contacts kept in the same database.
type DashboardView struct {
	Content  fyne.CanvasObject
	Total    *widget.Label
	Active   *widget.Label
	Pairs    *widget.Label
	Contacts *widget.Label
	Cards    map[string]*dashboardCard

	cat    *i18n.Catalog
	dbPath string
	boot   <-chan struct{}
}

func dashboardTab(cat *i18n.Catalog, dbPath string, actions DashboardActions) *DashboardView {
	v := &DashboardView{
		Total: widget.NewLabel(""), Active: widget.NewLabel(""), Pairs: widget.NewLabel(""),
		Contacts: widget.NewLabel(""),
		cat:      cat, dbPath: dbPath, Cards: map[string]*dashboardCard{},
	}
	for _, label := range []*widget.Label{v.Total, v.Active, v.Pairs} {
		label.TextStyle = fyne.TextStyle{Bold: true}
	}
	for _, label := range []*widget.Label{v.Contacts} {
		label.Wrapping = fyne.TextWrapWord
	}
	v.Cards["total"] = &dashboardCard{Card: widget.NewCard(cat.T("dashboard.total"), "", v.Total), action: actions.Pigeons}
	v.Cards["active"] = &dashboardCard{Card: widget.NewCard(cat.T("dashboard.active"), "", v.Active), action: actions.Pigeons}
	v.Cards["pairs"] = &dashboardCard{Card: widget.NewCard(cat.T("dashboard.pairs"), "", v.Pairs), action: actions.Pairs}
	v.Cards["contacts"] = &dashboardCard{Card: widget.NewCard(cat.T("dashboard.contacts"), "", v.Contacts), action: actions.Contacts}
	title := widget.NewLabelWithStyle(cat.T("dashboard.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	var addBtn fyne.CanvasObject
	if actions.NewPigeon != nil {
		b := widget.NewButtonWithIcon(cat.T("dashboard.new.pigeon"), theme.ContentAddIcon(), actions.NewPigeon)
		b.Importance = widget.HighImportance
		addBtn = b
	}
	grid := container.NewGridWithColumns(3,
		v.Cards["total"], v.Cards["active"], v.Cards["pairs"],
	)
	names := container.NewGridWithColumns(1, v.Cards["contacts"])
	parts := []fyne.CanvasObject{title}
	if addBtn != nil {
		parts = append(parts, addBtn)
	}
	parts = append(parts, grid, names)
	v.Content = container.NewPadded(container.NewVBox(parts...))
	v.boot = v.refresh()
	return v
}

// refresh reads the counters and the stored names off the window goroutine
// and closes the returned channel once the labels show the result.
func (v *DashboardView) refresh() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		counts, err := service.Overview(v.dbPath)
		contacts, contactErr := service.Contacts(v.dbPath)
		fyne.Do(func() {
			if err == nil {
				v.Total.SetText(strconv.Itoa(counts.Pigeons))
				v.Active.SetText(strconv.Itoa(counts.Active))
				v.Pairs.SetText(strconv.Itoa(counts.Pairs))
			}
			if contactErr == nil {
				v.Contacts.SetText(v.contactNames(contacts))
			}
			close(done)
		})
	}()
	return done
}

// loftNames shows the loft and its owner, so the fancier is visible on the
// dashboard as soon as the loft is stored.
func (v *DashboardView) loftNames(lofts []store.Loft) string {
	lines := make([]string, 0, len(lofts))
	for _, loft := range lofts {
		line := loft.Name
		if loft.Owner != "" {
			line += " — " + loft.Owner
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return v.cat.T("common.empty")
	}
	return strings.Join(lines, "\n")
}

// contactNames lists the contacts stored in the address book.
func (v *DashboardView) contactNames(contacts []store.Contact) string {
	lines := make([]string, 0, len(contacts))
	for _, contact := range contacts {
		line := contact.Name
		if contact.Role != "" {
			line += " — " + contact.Role
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return v.cat.T("common.empty")
	}
	return strings.Join(lines, "\n")
}

// errPhotoSubject is internal only: the visible text always comes from the
// catalogue, never from this sentinel.
var errPhotoSubject = errors.New("photo: subject required")

// photoOutcome is returned after the import worker ends so callers and tests
// can inspect the result without reading the dialog shown to the user.
type photoOutcome struct {
	imported *service.PhotoImport
	err      error
}

// PedigreeView generates the A4 document from the selected stored bird.
type PedigreeView struct {
	Content     fyne.CanvasObject
	Subject     *widget.Select
	PhotoButton *widget.Button

	w        fyne.Window
	cat      *i18n.Catalog
	dbPath   string
	selected string
	byLabel  map[string]string
	ready    <-chan struct{}
}

func pedigreeTab(w fyne.Window, cat *i18n.Catalog, dbPath string) *PedigreeView {
	v := &PedigreeView{
		w: w, cat: cat, dbPath: dbPath, byLabel: map[string]string{},
	}
	v.Subject = widget.NewSelect([]string{}, func(choice string) {
		v.selected = v.byLabel[choice]
	})
	save := widget.NewButtonWithIcon(cat.T("pedigree.export"), theme.DocumentSaveIcon(), func() {
		v.generate("save")
	})
	printBtn := widget.NewButtonWithIcon(cat.T("pedigree.print"), theme.MediaPlayIcon(), func() {
		v.generate("print")
	})
	open := widget.NewButton(cat.T("common.details"), func() { v.generate("open") })
	v.PhotoButton = widget.NewButton(cat.T("pedigree.photo.import"), func() { v.choosePhoto() })

	title := widget.NewLabelWithStyle(cat.T("pedigree.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	subtitle := widget.NewLabel(cat.T("app.tagline"))
	subtitle.Wrapping = fyne.TextWrapWord
	subject := container.NewHBox(widget.NewLabel(cat.T("pedigree.subject")), v.Subject)
	v.Content = container.NewPadded(container.NewVBox(
		title, subtitle, widget.NewSeparator(), subject,
		container.NewHBox(save, printBtn, open, v.PhotoButton),
	))
	v.ready = v.refresh()
	return v
}

// refresh fills the subject selector from the birds in the database. Each
// call waits for the previous one, so the initial load cannot outlive a later
// refresh or a caller that closes the database right after waiting.
func (v *PedigreeView) refresh() <-chan struct{} {
	previous := v.ready
	done := make(chan struct{})
	v.ready = done
	go func() {
		if previous != nil {
			<-previous
		}
		rows, err := service.Pigeons(v.dbPath, "")
		fyne.Do(func() {
			if err == nil {
				labels := make([]string, 0, len(rows))
				v.byLabel = make(map[string]string, len(rows))
				for _, bird := range rows {
					label := service.PigeonLabel(bird)
					labels = append(labels, label)
					v.byLabel[label] = bird.Ring
				}
				v.Subject.Options = labels
				v.Subject.Refresh()
				if len(labels) > 0 && v.selected == "" {
					v.Subject.SetSelected(labels[0])
					v.selected = v.byLabel[labels[0]]
				}
			}
			close(done)
		})
	}()
	return done
}

// choosePhoto asks for an image file for the selected ring. Selecting the
// subject is required because the import is keyed by ring, not by table row.
func (v *PedigreeView) choosePhoto() {
	if v.selected == "" {
		dialog.ShowInformation(v.cat.T("pedigree.title"), v.cat.T("pedigree.photo.required"), v.w)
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
			fyne.Do(func() {
				dialog.ShowError(errors.New(service.ErrorText(v.cat, readErr)), v.w)
			})
			return
		}
		v.importPhoto(path, data)
	}, v.w)
	resizeFileDialog(open)
	open.Show()
}

// importPhoto resizes and stores a photo for the selected ring off the window
// goroutine, then reports the outcome with a translated dialog.
func (v *PedigreeView) importPhoto(path string, data []byte) <-chan photoOutcome {
	done := make(chan photoOutcome, 1)
	go func() {
		outcome := photoOutcome{}
		if v.selected == "" {
			outcome.err = errPhotoSubject
		} else {
			outcome.imported, outcome.err = service.ImportPigeonPhoto(
				v.dbPath, v.selected, filepath.Base(path), data)
		}
		fyne.Do(func() {
			switch {
			case errors.Is(outcome.err, errPhotoSubject):
				dialog.ShowInformation(v.cat.T("pedigree.title"), v.cat.T("pedigree.photo.required"), v.w)
			case outcome.err != nil:
				dialog.ShowError(errors.New(service.ErrorText(v.cat, outcome.err)), v.w)
			default:
				dialog.ShowInformation(v.cat.T("pedigree.title"), v.cat.Tf("pedigree.photo.imported",
					outcome.imported.Attachment.OriginalName, outcome.imported.Width,
					outcome.imported.Height, outcome.imported.OutputBytes), v.w)
			}
			done <- outcome
			close(done)
		})
	}()
	return done
}

// generate writes the document and performs the requested action in a worker.
func (v *PedigreeView) generate(action string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		if v.selected == "" {
			fyne.Do(func() {
				dialog.ShowInformation(v.cat.T("pedigree.title"), v.cat.T("pedigree.empty"), v.w)
				close(done)
			})
			return
		}
		out, err := pdfPath(v.cat, v.dbPath, v.selected, 4)
		if err == nil {
			switch action {
			case "print":
				err = platform.Print(out)
			case "open":
				err = platform.Open(out)
			}
		}
		message := out
		fyne.Do(func() {
			if err != nil {
				if action == "print" {
					err = errors.New(v.cat.Tf("document.print.failed", out, err))
				}
				dialog.ShowError(err, v.w)
			} else {
				dialog.ShowInformation(v.cat.T("pedigree.title"), message, v.w)
			}
			close(done)
		})
	}()
	return done
}
