// SPDX-License-Identifier: MIT

// Command columgo is the desktop application.
package main

import (
	"errors"
	"fmt"
	"image/color"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/assets"
	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/nav"
	"github.com/nasp2000/columgo/internal/platform"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
	"github.com/nasp2000/columgo/internal/ui"
)

const (
	prefLanguage   = "language"
	prefTheme      = "theme"
	prefSimpleMode = "simple_mode"
	themeLight     = "light"
	themeDark      = "dark"
)

var (
	// Version is the ColumGo release version.
	Version = "1.1.0-dev"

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
	var setupErr error
	if dir, err := platform.DataDir(); err != nil {
		setupErr = err
	} else if err := platform.RedirectUserDirs(dir); err != nil {
		setupErr = err
	}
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
	if err == nil {
		err = setupErr
	}
	if err != nil {
		message := widget.NewLabel(cat.Tf("startup.data.failed", err.Error()))
		message.Wrapping = fyne.TextWrapWord
		w.SetContent(container.NewPadded(container.NewVBox(
			message, widget.NewButton(cat.T("common.close"), a.Quit),
		)))
		w.ShowAndRun()
		return
	}

	state := struct {
		races  bool
		simple bool
	}{races: true, simple: prefs.BoolWithFallback(prefSimpleMode, false)}

	var tabs *container.AppTabs
	var shellKeys []string
	selected := "dashboard"
	var build func()
	build = func() {
		if tabs != nil {
			if index := tabs.SelectedIndex(); index >= 0 && index < len(shellKeys) {
				selected = shellKeys[index]
			}
		}
		applyTheme(a, prefs)
		state.simple = prefs.BoolWithFallback(prefSimpleMode, false)
		tabs, shellKeys, _ = shell(w, a, cat, dbPath, func(next string) {
			prefs.SetString(prefLanguage, next)
			cat = i18n.New(next)
			build()
		}, state.races, state.simple)
		for index, key := range shellKeys {
			if key == selected {
				tabs.SelectIndex(index)
				break
			}
		}
		w.SetContent(tabs)
		installMenu(w, cat, menuActions{
			Backup:          func() { backupAction(w, cat, dbPath) },
			Restore:         func() { restoreAction(w, cat, dbPath, build) },
			Import:          func() { importPigeonsAction(w, cat, dbPath, build) },
			Export:          func() { exportPigeonsAction(w, cat, dbPath) },
			DataFolder:      func() { openDataFolder(w, cat) },
			COICalculator:   func() { showConsanguinityCalculator(w, cat, dbPath, "") },
			ColorCalculator: func() { showColorCalculator(w, cat) },
			ShowRaces:       state.races,
			ToggleRaces:     func() { state.races = !state.races; build() },
			Pedigree:        func() { openDocumentWindow(a, cat, dbPath, documentPedigree) },
			Flyer:           func() { openDocumentWindow(a, cat, dbPath, documentFlyer) },
			Help:            func() { showHelp(w, cat) },
			About:           func() { showAbout(w, cat) },
			Quit:            func() { a.Quit() },
		}, state.simple)
	}
	build()

	w.ShowAndRun()
}

// installMenu exposes only actions with real logic. The entries are grouped
// the way desktop applications usually are: File, View, Data, Documents and
// Help.
type menuActions struct {
	Backup          func()
	Restore         func()
	Import          func()
	Export          func()
	DataFolder      func()
	COICalculator   func()
	ColorCalculator func()
	Samples         func()
	ShowRaces       bool
	ToggleRaces     func()
	Pedigree        func()
	Flyer           func()
	Help            func()
	About           func()
	Quit            func()
}

func installMenu(w fyne.Window, cat *i18n.Catalog, a menuActions, simple bool) {
	handlers := map[nav.Action]func(){
		nav.ActionBackup: a.Backup, nav.ActionRestore: a.Restore, nav.ActionQuit: a.Quit,
		nav.ActionViewRaces: a.ToggleRaces,
		nav.ActionImportCSV: a.Import, nav.ActionExportCSV: a.Export,
		nav.ActionDataFolder:    a.DataFolder,
		nav.ActionCOICalculator: a.COICalculator, nav.ActionColorCalculator: a.ColorCalculator,
		nav.ActionPedigree: a.Pedigree, nav.ActionFlyer: a.Flyer,
		nav.ActionHelp: a.Help, nav.ActionAbout: a.About,
	}
	checked := map[nav.Action]bool{
		nav.ActionViewRaces: a.ShowRaces,
	}
	var menus []*fyne.Menu
	for _, group := range nav.Menus() {
		if simple && (group.LabelKey == "menu.view" || group.LabelKey == "menu.data") {
			continue
		}
		menu := fyne.NewMenu(cat.T(group.LabelKey))
		for _, spec := range group.Items {
			if spec.Separator {
				menu.Items = append(menu.Items, fyne.NewMenuItemSeparator())
				continue
			}
			handler, ok := handlers[spec.Action]
			if !ok || handler == nil {
				continue
			}
			item := fyne.NewMenuItem(cat.T(spec.LabelKey), handler)
			if spec.Checked {
				item.Checked = checked[spec.Action]
			}
			menu.Items = append(menu.Items, item)
		}
		menu.Items = trimSeparators(menu.Items)
		if len(menu.Items) > 0 {
			menus = append(menus, menu)
		}
	}
	w.SetMainMenu(fyne.NewMainMenu(menus...))
}

func trimSeparators(items []*fyne.MenuItem) []*fyne.MenuItem {
	out := items[:0]
	for _, item := range items {
		if item.IsSeparator && (len(out) == 0 || out[len(out)-1].IsSeparator) {
			continue
		}
		out = append(out, item)
	}
	for len(out) > 0 && out[len(out)-1].IsSeparator {
		out = out[:len(out)-1]
	}
	return out
}

const githubURL = "https://github.com/nasp2000/ColumGo"

// openExternal is a seam so the headless tests never start a browser.
var openExternal = platform.Open

// documentWindow is a seam so the menu tests can observe the document action
// without opening a second operating-system window.
var documentWindow = func(a fyne.App, title string) fyne.Window { return a.NewWindow(title) }

const (
	documentPedigree = "pedigree"
	documentFlyer    = "flyer"
)

// resizeFileDialog gives every open/save picker the same large, readable
// workspace independent of the parent window size.
func resizeFileDialog(d *dialog.FileDialog) {
	d.Resize(fyne.NewSize(920, 620))
}

// openDocumentWindow shows the pedigree or flyer in its own window, so the
// document generators live in a menu instead of taking permanent tab space.
func openDocumentWindow(a fyne.App, cat *i18n.Catalog, dbPath, kind string) fyne.Window {
	return openDocumentWindowFor(a, cat, dbPath, kind, "")
}

// openDocumentWindowFor opens the document and optionally preselects a pigeon
// ring, used when a photo in the dashboard gallery opens its pedigree.
func openDocumentWindowFor(a fyne.App, cat *i18n.Catalog, dbPath, kind, ring string) fyne.Window {
	title := cat.T("menu.documents.pedigree")
	if kind == documentFlyer {
		title = cat.T("menu.documents.flyer")
	}
	win := documentWindow(a, title)
	win.Resize(fyne.NewSize(820, 620))
	if kind == documentFlyer {
		win.SetContent(flyerTab(win, cat, dbPath).Content)
	} else {
		win.SetContent(pedigreeTabFor(win, cat, dbPath, ring).Content)
	}
	win.Show()
	return win
}

func showHelp(w fyne.Window, cat *i18n.Catalog) {
	scroll := container.NewVScroll(helpRichText(cat.T("menu.help.text")))
	scroll.SetMinSize(fyne.NewSize(620, 360))
	d := dialog.NewCustom(cat.T("menu.help.title"), cat.T("common.close"), scroll, w)
	d.Resize(fyne.NewSize(700, 520))
	d.Show()
}

const aboutTextWidth float32 = 440

// aboutEmblem keeps the pigeon icon inside the dialog on a dark rounded tile,
// so the pale bird stays visible against the light dialog background.
func aboutEmblem() fyne.CanvasObject {
	icon, err := assets.Icon()
	if err != nil {
		return nil
	}
	bg := canvas.NewRectangle(color.NRGBA{R: 0x14, G: 0x55, B: 0x63, A: 0xff})
	bg.CornerRadius = 14
	img := canvas.NewImageFromResource(fyne.NewStaticResource("columgo-about.png", icon))
	img.FillMode = canvas.ImageFillContain
	img.SetMinSize(fyne.NewSize(40, 40))
	return container.NewGridWrap(fyne.NewSize(60, 60), container.NewStack(bg, container.NewPadded(img)))
}

// aboutContent keeps the About dialog readable: every line is left aligned,
// the application name is the repository link and the description wraps inside
// the dialog width instead of crossing the box.
func aboutContent(cat *i18n.Catalog) fyne.CanvasObject {
	target, _ := url.Parse(githubURL)
	name := widget.NewHyperlink(cat.T("app.name"), target)
	name.TextStyle = fyne.TextStyle{Bold: true}
	name.Alignment = fyne.TextAlignLeading
	version := widget.NewLabelWithStyle(cat.Tf("menu.about.version", Version), fyne.TextAlignLeading, fyne.TextStyle{})
	license := widget.NewLabelWithStyle(cat.T("menu.about.license"), fyne.TextAlignLeading, fyne.TextStyle{})
	description := widget.NewLabelWithStyle(cat.T("menu.about.text"), fyne.TextAlignLeading, fyne.TextStyle{})
	description.Wrapping = fyne.TextWrapWord
	description.Resize(fyne.NewSize(aboutTextWidth, 10000))
	descriptionHeight := description.MinSize().Height
	wrapped := container.NewGridWrap(fyne.NewSize(aboutTextWidth, descriptionHeight), description)
	heading := container.NewVBox(name, version)
	header := heading
	if emblem := aboutEmblem(); emblem != nil {
		text := container.NewVBox(layout.NewSpacer(), name, version, layout.NewSpacer())
		header = container.NewBorder(nil, nil, container.NewCenter(emblem), nil, text)
	}
	box := container.NewVBox(
		header,
		widget.NewSeparator(),
		wrapped,
		widget.NewSeparator(),
		license,
	)
	return container.NewPadded(box)
}

func showAbout(w fyne.Window, cat *i18n.Catalog) {
	box := container.NewVBox(aboutContent(cat))
	d := dialog.NewCustom(cat.T("menu.about"), cat.T("common.close"), box, w)
	d.Resize(fyne.NewSize(520, 300))
	d.Show()
}

// helpRichText renders the help body with the first word of each paragraph in
// bold and one blank line between paragraphs, so long help text stays readable.
func helpRichText(body string) *widget.RichText {
	paragraphs := make([]string, 0)
	for _, line := range strings.Split(body, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			paragraphs = append(paragraphs, line)
		}
	}
	segments := make([]widget.RichTextSegment, 0, len(paragraphs)*3)
	bold := widget.RichTextStyleInline
	bold.TextStyle = fyne.TextStyle{Bold: true}
	for i, paragraph := range paragraphs {
		first, rest, _ := strings.Cut(paragraph, " ")
		segments = append(segments, &widget.TextSegment{
			Style: bold,
			Text:  first,
		})
		if rest != "" {
			segments = append(segments, &widget.TextSegment{
				Style: widget.RichTextStyleInline,
				Text:  " " + rest,
			})
		}
		if i < len(paragraphs)-1 {
			segments = append(segments, &widget.TextSegment{
				Style: widget.RichTextStyleInline,
				Text:  "\n\n",
			})
		}
	}
	text := widget.NewRichText(segments...)
	text.Wrapping = fyne.TextWrapWord
	return text
}

const maxPigeonCSVBytes = 4 << 20

// importPigeonsAction reads the CSV in the window goroutine, applies it off
// the UI goroutine and reloads every view when rows were written.
func importPigeonsAction(w fyne.Window, cat *i18n.Catalog, dbPath string, reload func()) {
	open := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		if reader == nil {
			return
		}
		data, readErr := io.ReadAll(io.LimitReader(reader, maxPigeonCSVBytes+1))
		_ = reader.Close()
		if readErr != nil {
			dialog.ShowError(readErr, w)
			return
		}
		if len(data) > maxPigeonCSVBytes {
			dialog.ShowError(errors.New(cat.T("menu.data.import.too.large")), w)
			return
		}
		go func() {
			result, err := service.ImportPigeons(dbPath, data)
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(errors.New(cat.Tf("menu.data.import.failed", err)), w)
					return
				}
				reload()
				dialog.ShowInformation(cat.T("menu.data.import"),
					cat.Tf("menu.data.import.done", result.Created, result.Updated, result.MissingParents), w)
			})
		}()
	}, w)
	resizeFileDialog(open)
	open.Show()
}

// exportPigeonsAction writes the catalogue through the same save dialog used
// by the document generators.
func exportPigeonsAction(w fyne.Window, cat *i18n.Catalog, dbPath string) {
	save := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		if writer == nil {
			return
		}
		target := writer.URI().Path()
		if err := writer.Close(); err != nil {
			dialog.ShowError(err, w)
			return
		}
		go func() {
			data, err := service.ExportPigeons(dbPath)
			if err == nil {
				err = os.WriteFile(target, data, 0o600)
			}
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(errors.New(cat.Tf("menu.data.export.failed", err)), w)
					return
				}
				dialog.ShowInformation(cat.T("menu.data.export"),
					cat.Tf("menu.data.export.done", target), w)
			})
		}()
	}, w)
	save.SetTitleText(cat.T("menu.data.export"))
	save.SetFileName(cat.Tf("menu.data.export.name", time.Now().Format("20060102-150405")))
	resizeFileDialog(save)
	save.Show()
}

func openDataFolder(w fyne.Window, cat *i18n.Catalog) {
	dir, err := platform.DataDir()
	if err == nil {
		err = openExternal(dir)
	}
	if err != nil {
		dialog.ShowError(errors.New(cat.Tf("menu.data.folder.failed", err)), w)
	}
}

// backupAction writes one zip with the database and the stored photographs.
// The save dialog owns the overwrite question; the bundle replaces the empty
// file it creates.
func backupAction(w fyne.Window, cat *i18n.Catalog, dbPath string) {
	save := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		if writer == nil {
			return
		}
		target := writer.URI().Path()
		if err := writer.Close(); err != nil {
			dialog.ShowError(err, w)
			return
		}
		go func() {
			err := service.BackupBundle(dbPath, target)
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(errors.New(cat.Tf("menu.file.backup.failed", err)), w)
					return
				}
				dialog.ShowInformation(cat.T("menu.file.backup"),
					cat.Tf("menu.file.backup.saved", target), w)
			})
		}()
	}, w)
	save.SetTitleText(cat.T("menu.file.backup"))
	save.SetFileName(cat.Tf("menu.file.backup.name", time.Now().Format("20060102-150405")))
	resizeFileDialog(save)
	save.Show()
}

// restoreAction asks for the bundle and confirms before replacing anything.
// The reload callback rebuilds every view so no stale row stays on screen.
func restoreAction(w fyne.Window, cat *i18n.Catalog, dbPath string, reload func()) {
	open := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		if reader == nil {
			return
		}
		archive := reader.URI().Path()
		_ = reader.Close()
		message := widget.NewLabel(cat.T("menu.file.restore.confirm"))
		message.Wrapping = fyne.TextWrapWord
		confirm := dialog.NewCustomConfirm(
			cat.T("menu.file.restore"),
			cat.T("menu.file.restore.action"),
			cat.T("common.cancel"),
			message,
			func(ok bool) {
				if !ok {
					return
				}
				go func() {
					err := service.RestoreBundle(archive, dbPath)
					fyne.Do(func() {
						if err != nil {
							dialog.ShowError(errors.New(cat.Tf("menu.file.restore.failed", err)), w)
							return
						}
						reload()
						dialog.ShowInformation(cat.T("menu.file.restore"),
							cat.T("menu.file.restore.done"), w)
					})
				}()
			}, w)
		confirm.Resize(fyne.NewSize(520, 240))
		confirm.Show()
	}, w)
	open.SetTitleText(cat.T("menu.file.restore"))
	resizeFileDialog(open)
	open.Show()
}

// shell builds the whole window for the current language. The races tab is
// optional because the View menu can hide it. Simple mode hides advanced tabs.
// refreshPigeonViews reloads the views that borrow the bird catalogue after a
// bird is added, edited, archived, deleted or photographed.
// refreshPigeonViews reloads the views that borrow the bird catalogue after a
// bird is added, edited, archived, deleted or photographed. The returned
// channel closes once all three reloads have reached the interface.
func refreshPigeonViews(dashboard *DashboardView, breeding *BreedingView, tree *FamilyTreeView) <-chan struct{} {
	var pending []<-chan struct{}
	if dashboard != nil {
		pending = append(pending, dashboard.refresh())
	}
	if breeding != nil {
		pending = append(pending, breeding.refresh())
	}
	if tree != nil {
		pending = append(pending, tree.refreshSubjects())
	}
	done := make(chan struct{})
	go func() {
		for _, ch := range pending {
			if ch != nil {
				<-ch
			}
		}
		close(done)
	}()
	return done
}

func shell(w fyne.Window, a fyne.App, cat *i18n.Catalog, dbPath string, onLang func(string), showRaces bool, simple bool) (*container.AppTabs, []string, <-chan struct{}) {
	var tabs *container.AppTabs
	var dashboardItem, pigeonsItem, breedingItem, racesItem, contactsItem, treeItem *container.TabItem

	// Simple mode never builds the hidden advanced tabs: building them used to
	// load their tables and photos at startup even when the user could not see
	// them, which matters on machines with little RAM.
	var tree *FamilyTreeView
	var breeding *BreedingView
	var dashboard *DashboardView
	actions := PigeonActions{Changed: func() {
		refreshPigeonViews(dashboard, breeding, tree)
	}}
	actions.ShowCOI = func(ring string) {
		showConsanguinityCalculator(w, cat, dbPath, ring)
	}
	if !simple {
		tree = familyTreeTab(w, cat, dbPath)
		treeItem = container.NewTabItemWithIcon(cat.T("nav.family.tree"), theme.GridIcon(), tree.Content)
		actions.ShowTree = func(ring string) {
			if tabs != nil {
				tabs.Select(treeItem)
			}
			tree.selectRing(ring)
		}
	}
	pigeons := pigeonsTab(w, cat, dbPath, actions)
	if !simple {
		breeding = breedingTab(w, cat, dbPath)
		breedingItem = container.NewTabItemWithIcon(cat.T("nav.breeding"), theme.ContentAddIcon(), breeding.Content)
	}
	contacts := contactsTab(w, cat, dbPath)
	dashboard = dashboardTab(cat, dbPath, DashboardActions{
		Pigeons: func() {
			if tabs != nil {
				tabs.Select(pigeonsItem)
			}
		},
		Pairs: func() {
			if tabs != nil && breedingItem != nil {
				tabs.Select(breedingItem)
			}
		},
		Contacts: func() {
			if tabs != nil {
				tabs.Select(contactsItem)
			}
		},
		NewPigeon: func() {
			if tabs != nil {
				tabs.Select(pigeonsItem)
			}
			pigeons.startNew()
		},
		Pedigree: func(ring string) {
			openDocumentWindowFor(a, cat, dbPath, documentPedigree, ring)
		},
	})

	dashboardItem = container.NewTabItemWithIcon(cat.T("nav.dashboard"), theme.HomeIcon(), dashboard.Content)
	pigeonsItem = container.NewTabItemWithIcon(cat.T("nav.pigeons"), theme.ListIcon(), pigeons.Content)
	contactsItem = container.NewTabItemWithIcon(cat.T("nav.contacts"), theme.AccountIcon(), contacts.Content)

	items := []*container.TabItem{dashboardItem, pigeonsItem}
	keys := []string{"dashboard", "pigeons"}
	loads := []<-chan struct{}{dashboard.boot, pigeons.boot}
	if !simple {
		items = append(items, breedingItem)
		keys = append(keys, "breeding")
		loads = append(loads, breeding.boot)
		if showRaces {
			racesItem = container.NewTabItemWithIcon(cat.T("nav.races"), theme.CalendarIcon(), ui.NewRacesTab(w, cat, dbPath).Content)
			items = append(items, racesItem)
			keys = append(keys, "races")
		}
	}
	items = append(items, contactsItem)
	keys = append(keys, "contacts")
	loads = append(loads, contacts.boot)
	if !simple {
		items = append(items, treeItem)
		keys = append(keys, "tree")
		loads = append(loads, tree.boot)
	}
	items = append(items, container.NewTabItemWithIcon(cat.T("nav.settings"), theme.SettingsIcon(), settingsTab(w, a, cat, dbPath, onLang, func() { onLang(cat.Lang()) })))
	keys = append(keys, "settings")
	tabs = container.NewAppTabs(items...)
	ready := make(chan struct{})
	go func() {
		for _, load := range loads {
			if load != nil {
				<-load
			}
		}
		close(ready)
	}()
	return tabs, keys, ready
}

func settingsTab(w fyne.Window, a fyne.App, cat *i18n.Catalog, dbPath string, onLang func(string), rebuild func()) fyne.CanvasObject {
	names := map[string]string{"pt-PT": "Português", "en": "English"}
	codes := map[string]string{"Português": "pt-PT", "English": "en"}

	lang := widget.NewSelect([]string{"Português", "English"}, func(choice string) {
		if code := codes[choice]; code != "" && code != cat.Lang() {
			onLang(code)
		}
	})
	lang.SetSelected(names[cat.Lang()])

	themeSel := themeSelect(a, cat)
	prefs := a.Preferences()
	simple := widget.NewCheck(cat.T("settings.simple.on"), nil)
	simple.SetChecked(prefs.BoolWithFallback(prefSimpleMode, false))
	simple.OnChanged = func(on bool) {
		prefs.SetBool(prefSimpleMode, on)
		if rebuild != nil {
			rebuild()
		}
	}

	demoMsg := widget.NewLabel("")
	demoMsg.Wrapping = fyne.TextWrapWord
	demoCheck := widget.NewCheck(cat.T("settings.demo.on"), nil)
	sOpen, _ := store.Open(dbPath)
	var isDemo bool
	if sOpen != nil {
		var val string
		if sOpen.DB().QueryRow(`SELECT value FROM setting WHERE key = 'samples.loaded'`).Scan(&val) == nil {
			isDemo = (val == "1")
		}
		sOpen.Close()
	}
	demoCheck.SetChecked(isDemo)
	demoCheck.OnChanged = func(on bool) {
		demoMsg.SetText("")
		var err error
		if on {
			_, err = service.SeedDemo(dbPath)
		} else {
			err = service.RemoveSeed(dbPath)
		}
		if err != nil {
			demoMsg.SetText(service.ErrorText(cat, err))
		}
		// Refresh checked state from actual DB
		sOpen, _ = store.Open(dbPath)
		if sOpen != nil {
			var val string
			if sOpen.DB().QueryRow(`SELECT value FROM setting WHERE key = 'samples.loaded'`).Scan(&val) == nil {
				demoCheck.SetChecked(val == "1")
			} else {
				demoCheck.SetChecked(false)
			}
			sOpen.Close()
		}
		if rebuild != nil {
			rebuild()
		}
	}

	dir, err := platform.DataDir()
	if err != nil {
		dir = err.Error()
	}

	sale := widget.NewEntry()
	sale.PlaceHolder = cat.T("settings.sale.placeholder")
	if saved, loadErr := service.LoadSaleLine(dbPath); loadErr == nil {
		sale.SetText(saved)
	}
	sale.OnChanged = func(text string) { _ = service.SaveSaleLine(dbPath, text) }

	form := widget.NewForm(
		widget.NewFormItem(cat.T("settings.language"), lang),
		widget.NewFormItem(cat.T("settings.theme"), themeSel),
		widget.NewFormItem(cat.T("settings.simple"), simple),
		widget.NewFormItem(cat.T("settings.demo"), demoCheck),
		widget.NewFormItem(cat.T("settings.sale"), sale),
		widget.NewFormItem(cat.T("settings.data"), widget.NewLabel(dir)),
	)

	title := widget.NewLabelWithStyle(cat.T("settings.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	about := widget.NewLabel(fmt.Sprintf("%s — %s", cat.T("app.name"), cat.T("app.tagline")))
	about.Wrapping = fyne.TextWrapWord

	return container.NewPadded(container.NewVBox(title, form, demoMsg, widget.NewSeparator(), about))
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
	return pedigreePath(cat, dbPath, ring, generations, "pedigree-4", false)
}

func pedigreePath(cat *i18n.Catalog, dbPath, ring string, generations int, template string, asPNG bool) (string, error) {
	labels := service.PedigreeLabels{Owner: cat.T("pigeons.loft.owner"), Loft: cat.T("pigeons.field.loft")}
	dir, err := platform.ExportsDir()
	if err != nil {
		return "", err
	}
	if asPNG {
		data, err := service.PedigreePNG(dbPath, ring, template, cat.T("pedigree.title"), generations, labels)
		if err != nil {
			return "", err
		}
		out := filepath.Join(dir, "pedigree.png")
		if err := os.WriteFile(out, data, 0o600); err != nil {
			return "", err
		}
		return out, nil
	}
	input, err := service.PedigreeDataWithLabels(dbPath, ring, cat.T("pedigree.title"), generations, labels)
	if err != nil {
		return "", err
	}
	raw, err := assets.Template(template + ".json")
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
	out := filepath.Join(dir, "pedigree.pdf")
	if err := os.WriteFile(out, pdf, 0o600); err != nil {
		return "", err
	}
	return out, nil
}
