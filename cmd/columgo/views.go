// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"sync/atomic"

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

// DashboardView exposes its labels so tests can assert the stored counters.
type DashboardView struct {
	Content fyne.CanvasObject
	Total   *widget.Label
	Active  *widget.Label
	Pairs   *widget.Label

	cat    *i18n.Catalog
	dbPath string
}

func dashboardTab(cat *i18n.Catalog, dbPath string) *DashboardView {
	v := &DashboardView{
		Total: widget.NewLabel(""), Active: widget.NewLabel(""), Pairs: widget.NewLabel(""),
		cat: cat, dbPath: dbPath,
	}
	for _, label := range []*widget.Label{v.Total, v.Active, v.Pairs} {
		label.TextStyle = fyne.TextStyle{Bold: true}
	}
	title := widget.NewLabelWithStyle(cat.T("dashboard.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	grid := container.NewGridWithColumns(3,
		widget.NewCard(cat.T("dashboard.total"), "", v.Total),
		widget.NewCard(cat.T("dashboard.active"), "", v.Active),
		widget.NewCard(cat.T("dashboard.pairs"), "", v.Pairs),
	)
	v.Content = container.NewPadded(container.NewVBox(title, grid))
	v.refresh()
	return v
}

// refresh reads the counters off the window goroutine and closes the returned
// channel once the labels show the result.
func (v *DashboardView) refresh() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		counts, err := service.Overview(v.dbPath)
		fyne.Do(func() {
			if err == nil {
				v.Total.SetText(strconv.Itoa(counts.Pigeons))
				v.Active.SetText(strconv.Itoa(counts.Active))
				v.Pairs.SetText(strconv.Itoa(counts.Pairs))
			}
			close(done)
		})
	}()
	return done
}

// PigeonsView shows the rows in the database, filtered by its search field.
type PigeonsView struct {
	Content fyne.CanvasObject
	Table   *widget.Table
	Search  *widget.Entry

	cat    *i18n.Catalog
	dbPath string
	rows   []store.Pigeon
	header []string
	seq    uint64
}

func pigeonsTab(cat *i18n.Catalog, dbPath string) *PigeonsView {
	v := &PigeonsView{
		cat: cat, dbPath: dbPath,
		header: []string{
			cat.T("pigeons.column.ring"), cat.T("pigeons.column.name"),
			cat.T("pigeons.column.sex"), cat.T("pigeons.column.year"),
			cat.T("pigeons.column.status"),
		},
	}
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
	v.Table.SetColumnWidth(0, 190)
	v.Table.SetColumnWidth(1, 160)
	v.Table.SetColumnWidth(2, 70)
	v.Table.SetColumnWidth(3, 70)
	v.Table.SetColumnWidth(4, 150)
	v.Table.SetRowHeight(0, 34)

	v.Search = widget.NewEntry()
	v.Search.SetPlaceHolder(cat.T("pigeons.search"))
	v.Search.OnChanged = func(query string) { v.reload(query) }

	title := widget.NewLabelWithStyle(cat.T("pigeons.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	top := container.NewVBox(title, v.Search)
	v.Content = container.NewPadded(container.NewBorder(top, nil, nil, nil, v.Table))
	v.reload("")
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
		switch bird.Sex {
		case "M":
			return v.cat.T("sex.male")
		case "F":
			return v.cat.T("sex.female")
		default:
			return v.cat.T("sex.unknown")
		}
	case 3:
		if bird.RingYear == 0 {
			return ""
		}
		return strconv.Itoa(bird.RingYear)
	case 4:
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

// reload queries the store off the window goroutine and refreshes the table
// only on the window goroutine. Only the newest query may update the table: a
// slower earlier search must not overwrite the text the user is now seeing.
func (v *PigeonsView) reload(query string) <-chan struct{} {
	done := make(chan struct{})
	seq := atomic.AddUint64(&v.seq, 1)
	go func() {
		rows, err := service.Pigeons(v.dbPath, query)
		fyne.Do(func() {
			if err == nil && seq == atomic.LoadUint64(&v.seq) {
				v.rows = rows
				v.Table.Refresh()
			}
			close(done)
		})
	}()
	return done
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
	dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil || reader == nil {
			return
		}
		path := reader.URI().Path()
		data, readErr := io.ReadAll(reader)
		_ = reader.Close()
		if readErr != nil {
			fyne.Do(func() {
				dialog.ShowError(errors.New(service.ErrorText(v.cat, readErr)), v.w)
			})
			return
		}
		v.importPhoto(path, data)
	}, v.w).Show()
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
				dialog.ShowError(err, v.w)
			} else {
				dialog.ShowInformation(v.cat.T("pedigree.title"), message, v.w)
			}
			close(done)
		})
	}()
	return done
}
