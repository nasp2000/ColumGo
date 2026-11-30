// SPDX-License-Identifier: MIT

// Command columgo is the desktop application.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/assets"
	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/platform"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/ui"
)

const (
	prefLanguage = "language"
	prefTheme    = "theme"
	themeLight   = "light"
	themeDark    = "dark"
)

var (
	lightAppTheme fyne.Theme = theme.LightTheme()
	darkAppTheme  fyne.Theme = theme.DarkTheme()
)

// themeForName keeps one mapping for startup, the selector and tests. An
// unknown preference falls back to the documented light default.
func themeForName(name string) fyne.Theme {
	if name == themeDark {
		return darkAppTheme
	}
	return lightAppTheme
}

func applyTheme(a fyne.App, prefs fyne.Preferences) {
	a.Settings().SetTheme(themeForName(prefs.StringWithFallback(prefTheme, themeLight)))
}

func main() {
	a := app.NewWithID("io.github.nasp2000.columgo")
	if icon, err := assets.Icon(); err == nil {
		a.SetIcon(fyne.NewStaticResource("columgo.png", icon))
	}

	prefs := a.Preferences()
	applyTheme(a, prefs)
	cat := i18n.New(prefs.StringWithFallback(prefLanguage, i18n.DefaultLang))

	w := a.NewWindow("ColumGo")
	w.Resize(fyne.NewSize(1024, 640))
	w.CenterOnScreen()

	dbPath, err := service.DatabasePath()
	if err != nil {
		dialog.ShowError(err, w)
	}

	var build func()
	build = func() {
		applyTheme(a, prefs)
		w.SetContent(shell(w, a, cat, dbPath, func(next string) {
			prefs.SetString(prefLanguage, next)
			cat = i18n.New(next)
			build()
		}))
		installMenu(w, cat, func() { sampleAction(w, cat, dbPath, build) })
	}
	build()

	w.ShowAndRun()
}

// installMenu exposes only actions with real logic.
func installMenu(w fyne.Window, cat *i18n.Catalog, onSamples func()) {
	w.SetMainMenu(fyne.NewMainMenu(fyne.NewMenu(cat.T("menu.samples"),
		fyne.NewMenuItem(cat.T("menu.samples.load"), onSamples))))
}

// sampleAction loads the samples off the window goroutine and rebuilds the
// tabs so every counter and table shows the stored rows.
func sampleAction(w fyne.Window, cat *i18n.Catalog, dbPath string, refreshed func()) {
	go func() {
		data, err := service.SeedDemo(dbPath)
		fyne.Do(func() {
			if err != nil {
				dialog.ShowError(errors.New(service.ErrorText(cat, err)), w)
			} else {
				dialog.ShowInformation(cat.T("menu.samples"), cat.Tf("samples.loaded", len(data.Pigeons)), w)
			}
			if refreshed != nil {
				refreshed()
			}
		})
	}()
}

// shell builds the whole window for the current language.
func shell(w fyne.Window, a fyne.App, cat *i18n.Catalog, dbPath string, onLang func(string)) fyne.CanvasObject {
	tabs := container.NewAppTabs(
		container.NewTabItemWithIcon(cat.T("nav.dashboard"), theme.HomeIcon(), dashboardTab(cat, dbPath).Content),
		container.NewTabItemWithIcon(cat.T("nav.pigeons"), theme.ListIcon(), pigeonsTab(cat, dbPath).Content),
		container.NewTabItemWithIcon(cat.T("nav.pedigree"), theme.DocumentIcon(), pedigreeTab(w, cat, dbPath).Content),
		container.NewTabItemWithIcon(cat.T("nav.flyer"), theme.DocumentIcon(), flyerTab(w, cat, dbPath).Content),
		container.NewTabItemWithIcon(cat.T("nav.races"), theme.CalendarIcon(), ui.NewRacesTab(w, cat, dbPath).Content),
		container.NewTabItemWithIcon(cat.T("nav.contacts"), theme.AccountIcon(), contactsTab(w, cat, dbPath).Content),
		container.NewTabItemWithIcon(cat.T("nav.family.tree"), theme.GridIcon(), familyTreeTab(w, cat, dbPath).Content),
		container.NewTabItemWithIcon(cat.T("nav.settings"), theme.SettingsIcon(), settingsTab(w, a, cat, onLang)),
	)
	tabs.SetTabLocation(container.TabLocationTop)
	return tabs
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

	themeSel := themeSelect(a, cat)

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

// themeSelect persists the choice in the same preferences as the language,
// because Fyne's SetTheme only changes the running session.
func themeSelect(a fyne.App, cat *i18n.Catalog) *widget.Select {
	labels := map[string]string{
		themeLight: cat.T("settings.theme.light"),
		themeDark:  cat.T("settings.theme.dark"),
	}
	codes := map[string]string{
		cat.T("settings.theme.light"): themeLight,
		cat.T("settings.theme.dark"):  themeDark,
	}
	prefs := a.Preferences()
	sel := widget.NewSelect([]string{labels[themeLight], labels[themeDark]}, func(choice string) {
		prefs.SetString(prefTheme, codes[choice])
		applyTheme(a, prefs)
	})
	sel.SetSelected(labels[prefs.StringWithFallback(prefTheme, themeLight)])
	return sel
}

// pdfPath renders one pedigree from stored data in the caller's goroutine.
func pdfPath(cat *i18n.Catalog, dbPath, ring string, generations int) (string, error) {
	input, err := service.PedigreeData(dbPath, ring, cat.T("pedigree.title"), generations)
	if err != nil {
		return "", err
	}
	raw, err := assets.Template("pedigree-4.json")
	if err != nil {
		return "", err
	}
	style, err := doc.LoadStyle(raw)
	if err != nil {
		return "", err
	}
	input.Style = style
	pdf, err := doc.RenderPDF(doc.Pedigree(*input))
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
