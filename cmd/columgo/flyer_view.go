// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"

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

// flyerExportsDir is a seam so tests can export into a temporary folder.
var flyerExportsDir = platform.ExportsDir

// FlyerView generates the A4 flyer from the selected stored pigeon. Its
// selector and content are exported so tests can drive the real view.
type FlyerView struct {
	Content fyne.CanvasObject
	Subject *widget.Select

	w        fyne.Window
	cat      *i18n.Catalog
	dbPath   string
	selected string
	byLabel  map[string]string
}

func flyerTab(w fyne.Window, cat *i18n.Catalog, dbPath string) *FlyerView {
	v := &FlyerView{
		w: w, cat: cat, dbPath: dbPath, byLabel: map[string]string{},
	}
	v.Subject = widget.NewSelect([]string{}, func(choice string) {
		v.selected = v.byLabel[choice]
	})
	save := widget.NewButtonWithIcon(cat.T("flyer.export"), theme.DocumentSaveIcon(), func() {
		v.generate("save")
	})
	printBtn := widget.NewButtonWithIcon(cat.T("flyer.print"), theme.MediaPlayIcon(), func() {
		v.generate("print")
	})
	open := widget.NewButton(cat.T("flyer.open"), func() { v.generate("open") })

	title := widget.NewLabelWithStyle(cat.T("flyer.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	subtitle := widget.NewLabel(cat.T("app.tagline"))
	subtitle.Wrapping = fyne.TextWrapWord
	subject := container.NewHBox(widget.NewLabel(cat.T("flyer.subject")), v.Subject)
	v.Content = container.NewPadded(container.NewVBox(
		title, subtitle, widget.NewSeparator(), subject,
		container.NewHBox(save, printBtn, open),
	))
	v.refresh()
	return v
}

// refresh fills the subject selector from the birds in the database.
func (v *FlyerView) refresh() <-chan struct{} {
	done := make(chan struct{})
	go func() {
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

// generate writes the flyer to exports, records it in the store and performs
// the requested action off the window goroutine, as the pedigree view does.
func (v *FlyerView) generate(action string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		if v.selected == "" {
			fyne.Do(func() {
				dialog.ShowInformation(v.cat.T("flyer.title"), v.cat.T("flyer.empty"), v.w)
				close(done)
			})
			return
		}
		out, err := v.write()
		if err == nil {
			switch action {
			case "print":
				err = platform.Print(out)
			case "open":
				err = platform.Open(out)
			}
		}
		fyne.Do(func() {
			if err != nil {
				dialog.ShowError(err, v.w)
			} else {
				dialog.ShowInformation(v.cat.T("flyer.title"), out, v.w)
			}
			close(done)
		})
	}()
	return done
}

// write renders, records and exports one flyer, returning the exported path.
func (v *FlyerView) write() (string, error) {
	s, err := store.Open(v.dbPath)
	if err != nil {
		return "", err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(v.selected)
	if err != nil {
		return "", err
	}
	labels := service.FlyerLabels{
		Title:    v.cat.T("flyer.title"),
		Contacts: v.cat.T("flyer.contacts"),
	}
	pdf, err := service.FlyerPDFFor(s, bird, "flyer-a4", labels)
	if err != nil {
		return "", err
	}
	if _, err := s.RecordDocument(store.DocumentInput{
		Kind: store.DocumentFlyer, TemplateID: "flyer-a4", EntityID: bird.ID,
		Params: `{"template":"flyer-a4"}`, Data: pdf,
	}); err != nil {
		return "", err
	}
	dir, err := flyerExportsDir()
	if err != nil {
		return "", err
	}
	out := filepath.Join(dir, "flyer.pdf")
	if err := os.WriteFile(out, pdf, 0o644); err != nil {
		return "", err
	}
	return out, nil
}
