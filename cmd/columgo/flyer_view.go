// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strconv"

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
	Content     fyne.CanvasObject
	Subject     *widget.Select
	Generations *widget.Select
	ContactPick *widget.CheckGroup

	w        fyne.Window
	cat      *i18n.Catalog
	dbPath   string
	selected string
	byLabel  map[string]string
	contacts []store.Contact
	step     int
	body     *fyne.Container
	status   *widget.Label
	stepLbl  *widget.Label
	boot     <-chan struct{}

	// previewShown is a test seam for the preview dialog; nil opens it.
	previewShown func(*image.RGBA)
}

func flyerTab(w fyne.Window, cat *i18n.Catalog, dbPath string) *FlyerView {
	v := &FlyerView{w: w, cat: cat, dbPath: dbPath, byLabel: map[string]string{}, step: 1}
	v.Subject = widget.NewSelect([]string{}, func(choice string) { v.selected = v.byLabel[choice]; v.renderStep() })
	v.Generations = widget.NewSelect([]string{"0", "3", "4"}, nil)
	v.Generations.SetSelected("3")
	v.ContactPick = widget.NewCheckGroup([]string{}, nil)
	v.status = widget.NewLabel("")
	v.status.Wrapping = fyne.TextWrapWord
	v.stepLbl = widget.NewLabel("")
	title := widget.NewLabelWithStyle(cat.T("flyer.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	subtitle := widget.NewLabel(cat.T("flyer.wizard.subtitle"))
	subtitle.Wrapping = fyne.TextWrapWord
	v.body = container.NewVBox()
	prev := widget.NewButton(cat.T("flyer.wizard.back"), func() {
		if v.step > 1 {
			v.step--
			v.renderStep()
		}
	})
	next := widget.NewButton(cat.T("flyer.wizard.next"), func() {
		if v.step < 4 {
			v.step++
			v.renderStep()
		}
	})
	v.Content = container.NewPadded(container.NewVBox(title, subtitle, widget.NewSeparator(), v.stepLbl, v.body, container.NewHBox(prev, next), v.status))
	v.renderStep()
	v.boot = v.refresh()
	return v
}

func (v *FlyerView) renderStep() {
	v.stepLbl.SetText(v.cat.Tf("flyer.wizard.step", v.step, 4))
	v.body.Objects = nil
	switch v.step {
	case 1:
		photo := widget.NewButton(v.cat.T("pedigree.photo.import"), func() { v.choosePhoto() })
		v.body.Add(widget.NewLabel(v.cat.T("flyer.wizard.pick.pigeon")))
		v.body.Add(container.NewHBox(widget.NewLabel(v.cat.T("flyer.subject")), v.Subject))
		v.body.Add(photo)
	case 2:
		v.body.Add(widget.NewLabel(v.cat.T("flyer.wizard.pick.generations")))
		v.body.Add(container.NewHBox(widget.NewLabel(v.cat.T("pedigree.generations")), v.Generations))
	case 3:
		v.body.Add(widget.NewLabel(v.cat.T("flyer.wizard.pick.contacts")))
		v.body.Add(widget.NewCard(catText(v.cat, "flyer.contacts"), catText(v.cat, "flyer.contacts.pick"), container.NewVScroll(v.ContactPick)))
	case 4:
		preview := widget.NewButtonWithIcon(v.cat.T("flyer.preview"), theme.VisibilityIcon(), func() { v.preview() })
		save := widget.NewButtonWithIcon(v.cat.T("flyer.export"), theme.DocumentSaveIcon(), func() { v.generate("save") })
		printBtn := widget.NewButtonWithIcon(v.cat.T("flyer.print"), theme.MediaPlayIcon(), func() { v.generate("print") })
		open := widget.NewButton(v.cat.T("flyer.open"), func() { v.generate("open") })
		v.body.Add(widget.NewLabel(v.cat.T("flyer.wizard.review")))
		v.body.Add(widget.NewLabel(v.summary()))
		v.body.Add(container.NewHBox(preview, save, printBtn, open))
	}
	v.body.Refresh()
}

func catText(cat *i18n.Catalog, key string) string { return cat.T(key) }

func (v *FlyerView) summary() string {
	name := v.Subject.Selected
	gens := v.Generations.Selected
	if gens == "" {
		gens = "3"
	}
	return v.cat.Tf("flyer.wizard.summary", name, gens, strconv.Itoa(len(v.ContactPick.Selected)))
}

func (v *FlyerView) choosePhoto() {
	if v.selected == "" {
		v.status.SetText(v.cat.T("pedigree.photo.required"))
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
			fyne.Do(func() { v.status.SetText(service.ErrorText(v.cat, readErr)) })
			return
		}
		go func() {
			imported, impErr := service.ImportPigeonPhoto(v.dbPath, v.selected, filepath.Base(path), data)
			fyne.Do(func() {
				if impErr != nil {
					v.status.SetText(service.ErrorText(v.cat, impErr))
					return
				}
				v.status.SetText(v.cat.Tf("pedigree.photo.imported", imported.Attachment.OriginalName, imported.Width, imported.Height, imported.OutputBytes))
			})
		}()
	}, v.w)
	resizeFileDialog(open)
	open.Show()
}

// refresh fills the subject selector from the birds in the database.
func (v *FlyerView) refresh() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		rows, err := service.Pigeons(v.dbPath, "")
		contacts, _ := service.Contacts(v.dbPath)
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
			v.contacts = contacts
			opts := make([]string, 0, len(contacts))
			for _, c := range contacts {
				line := c.Name
				if c.Phone != "" {
					line += " " + c.Phone
				}
				if c.Email != "" {
					line += " " + c.Email
				}
				opts = append(opts, line)
			}
			v.ContactPick.Options = opts
			v.ContactPick.Selected = append([]string{}, opts...)
			v.ContactPick.Refresh()
			close(done)
		})
	}()
	return done
}

// flyerGenerations maps the wizard's selector text to the service generation
// count. Unknown text falls back to the no-tree flyer.
func flyerGenerations(selected string) int {
	switch selected {
	case "3":
		return 3
	case "4":
		return 4
	default:
		return 0
	}
}

// preview renders the same A4 model as the PDF with the current wizard
// choices and displays it without writing a file or recording a document.
func (v *FlyerView) preview() {
	ring := v.selected
	gens := flyerGenerations(v.Generations.Selected)
	contacts := append([]string(nil), v.ContactPick.Selected...)
	labels := service.FlyerLabels{
		Title:    v.cat.T("flyer.title"),
		Contacts: v.cat.T("flyer.contacts"),
		Owner:    v.cat.T("pigeons.loft.owner"),
		Loft:     v.cat.T("pigeons.field.loft"),
	}
	go func() {
		img, err := flyerPreviewImage(v.dbPath, ring, gens, contacts, labels)
		fyne.Do(func() {
			if err != nil {
				dialog.ShowError(err, v.w)
				return
			}
			if v.previewShown != nil {
				v.previewShown(img)
				return
			}
			showFlyerPreview(v.w, v.cat, img)
		})
	}()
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
				if action == "print" {
					err = fmt.Errorf("%s", v.cat.Tf("document.print.failed", out, err))
				}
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
		Owner:    v.cat.T("pigeons.loft.owner"),
		Loft:     v.cat.T("pigeons.field.loft"),
	}
	gens := flyerGenerations(v.Generations.Selected)
	contactLines := v.ContactPick.Selected
	pdf, err := service.FlyerPDFForOptions(s, bird, "flyer-a4", labels, gens, contactLines)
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
	if err := os.WriteFile(out, pdf, 0o600); err != nil {
		return "", err
	}
	return out, nil
}
