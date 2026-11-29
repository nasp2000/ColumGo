// SPDX-License-Identifier: MIT

// Command columgo is the desktop application.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/assets"
	"github.com/nasp2000/columgo/internal/demo"
	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/platform"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/ui"
)

func main() {
	a := app.NewWithID("io.github.nasp2000.columgo")
	if icon, err := assets.Icon(); err == nil {
		a.SetIcon(fyne.NewStaticResource("columgo.png", icon))
	}

	prefs := a.Preferences()
	cat := i18n.New(prefs.StringWithFallback("language", i18n.DefaultLang))

	w := a.NewWindow("ColumGo")
	w.Resize(fyne.NewSize(1024, 640))
	w.CenterOnScreen()

	dbPath, err := service.DatabasePath()
	if err != nil {
		dialog.ShowError(err, w)
	}

	var build func()
	build = func() {
		w.SetContent(shell(w, a, cat, dbPath, func(next string) {
			prefs.SetString("language", next)
			cat = i18n.New(next)
			build()
		}))
	}
	build()

	w.ShowAndRun()
}

// shell builds the whole window for the current language.
func shell(w fyne.Window, a fyne.App, cat *i18n.Catalog, dbPath string, onLang func(string)) fyne.CanvasObject {
	tabs := container.NewAppTabs(
		container.NewTabItemWithIcon(cat.T("nav.dashboard"), theme.HomeIcon(), dashboardTab(cat)),
		container.NewTabItemWithIcon(cat.T("nav.pigeons"), theme.ListIcon(), pigeonsTab(cat)),
		container.NewTabItemWithIcon(cat.T("nav.pedigree"), theme.DocumentIcon(), pedigreeTab(w, cat)),
		container.NewTabItemWithIcon(cat.T("nav.races"), theme.CalendarIcon(), ui.NewRacesTab(w, cat, dbPath).Content),
		container.NewTabItemWithIcon(cat.T("nav.settings"), theme.SettingsIcon(), settingsTab(w, a, cat, onLang)),
	)
	tabs.SetTabLocation(container.TabLocationTop)
	return tabs
}

func dashboardTab(cat *i18n.Catalog) fyne.CanvasObject {
	card := func(title, value string) fyne.CanvasObject {
		v := widget.NewLabel(value)
		v.TextStyle = fyne.TextStyle{Bold: true}
		return widget.NewCard(title, "", v)
	}
	title := widget.NewLabelWithStyle(cat.T("dashboard.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	grid := container.NewGridWithColumns(2,
		card(cat.T("dashboard.active"), "128"),
		card(cat.T("dashboard.pairs"), "34"),
		card(cat.T("dashboard.reminders"), "5"),
		card(cat.T("dashboard.backup"), "—"),
	)
	return container.NewPadded(container.NewVBox(title, grid))
}

func pigeonsTab(cat *i18n.Catalog) fyne.CanvasObject {
	rows := demo.Pigeons()
	headers := []string{
		cat.T("pigeons.column.ring"),
		cat.T("pigeons.column.name"),
		cat.T("pigeons.column.sex"),
		cat.T("pigeons.column.year"),
		cat.T("pigeons.column.status"),
	}
	cell := func(r demo.Row, col int) string {
		switch col {
		case 0:
			return r.Ring
		case 1:
			return r.Name
		case 2:
			return r.Sex
		case 3:
			return r.Year
		default:
			return r.Status
		}
	}

	table := widget.NewTable(
		func() (int, int) { return len(rows) + 1, len(headers) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			label := o.(*widget.Label)
			if id.Row == 0 {
				label.TextStyle = fyne.TextStyle{Bold: true}
				label.SetText(headers[id.Col])
				return
			}
			label.TextStyle = fyne.TextStyle{}
			label.SetText(cell(rows[id.Row-1], id.Col))
		},
	)
	table.SetColumnWidth(0, 190)
	table.SetColumnWidth(1, 160)
	table.SetColumnWidth(2, 70)
	table.SetColumnWidth(3, 70)
	table.SetColumnWidth(4, 150)
	table.SetRowHeight(0, 34)

	search := widget.NewEntry()
	search.SetPlaceHolder(cat.T("pigeons.search"))
	title := widget.NewLabelWithStyle(cat.T("pigeons.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	top := container.NewVBox(title, search)

	return container.NewPadded(container.NewBorder(top, nil, nil, nil, table))
}

func pedigreeTab(w fyne.Window, cat *i18n.Catalog) fyne.CanvasObject {
	generate := func() (string, error) {
		raw, err := assets.Template("pedigree-4.json")
		if err != nil {
			return "", err
		}
		style, err := doc.LoadStyle(raw)
		if err != nil {
			return "", err
		}
		d := doc.Pedigree(doc.PedigreeInput{
			Title:        cat.T("pedigree.title"),
			Loft:         demo.Contacts()[0],
			Contacts:     demo.Contacts(),
			Tree:         demo.Tree(),
			Style:        style,
			Generated:    time.Now(),
			COI:          0.0625,
			Completeness: 0.75,
		})
		pdf, err := doc.RenderPDF(d)
		if err != nil {
			return "", err
		}
		dir, err := platform.ExportsDir()
		if err != nil {
			return "", err
		}
		out := filepath.Join(dir, "pedigree.pdf")
		if err := os.WriteFile(out, pdf, 0o644); err != nil {
			return "", err
		}
		return out, nil
	}

	save := widget.NewButtonWithIcon(cat.T("pedigree.export"), theme.DocumentSaveIcon(), func() {
		out, err := generate()
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		dialog.ShowInformation(cat.T("pedigree.title"), out, w)
	})
	printBtn := widget.NewButtonWithIcon(cat.T("pedigree.print"), theme.MediaPlayIcon(), func() {
		out, err := generate()
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		if err := platform.Print(out); err != nil {
			dialog.ShowError(err, w)
			return
		}
		dialog.ShowInformation(cat.T("pedigree.print"), out, w)
	})
	open := widget.NewButton(cat.T("common.details"), func() {
		out, err := generate()
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		if err := platform.Open(out); err != nil {
			dialog.ShowError(err, w)
		}
	})

	title := widget.NewLabelWithStyle(cat.T("pedigree.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	subtitle := widget.NewLabel(cat.T("app.tagline"))
	subtitle.Wrapping = fyne.TextWrapWord

	return container.NewPadded(container.NewVBox(
		title,
		subtitle,
		widget.NewSeparator(),
		container.NewHBox(save, printBtn, open),
	))
}

func settingsTab(w fyne.Window, a fyne.App, cat *i18n.Catalog, onLang func(string)) fyne.CanvasObject {
	names := map[string]string{"pt-PT": "Português", "en": "English"}
	codes := map[string]string{"Português": "pt-PT", "English": "en"}

	lang := widget.NewSelect([]string{"Português", "English"}, func(choice string) {
		if code := codes[choice]; code != "" && code != cat.Lang() {
			onLang(code)
		}
	})
	lang.SetSelected(names[cat.Lang()])

	themes := map[string]string{
		cat.T("settings.theme.light"): "light",
		cat.T("settings.theme.dark"):  "dark",
	}
	themeSel := widget.NewSelect([]string{cat.T("settings.theme.light"), cat.T("settings.theme.dark")}, func(choice string) {
		if themes[choice] == "dark" {
			a.Settings().SetTheme(theme.DarkTheme())
			return
		}
		a.Settings().SetTheme(theme.LightTheme())
	})
	dir, err := platform.DataDir()
	if err != nil {
		dir = err.Error()
	}

	form := widget.NewForm(
		widget.NewFormItem(cat.T("settings.language"), lang),
		widget.NewFormItem(cat.T("settings.theme"), themeSel),
		widget.NewFormItem(cat.T("settings.data"), widget.NewLabel(dir)),
	)

	title := widget.NewLabelWithStyle(cat.T("settings.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	about := widget.NewLabel(fmt.Sprintf("%s — %s", cat.T("app.name"), cat.T("app.tagline")))
	about.Wrapping = fyne.TextWrapWord

	return container.NewPadded(container.NewVBox(title, form, widget.NewSeparator(), about))
}
