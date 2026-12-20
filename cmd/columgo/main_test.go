// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/i18n"
)

// The window must expose the races tab when the View menu keeps it visible,
// and omit it when hidden. The document generators live in the menu bar.
func TestShellTabGroups(t *testing.T) {
	app := test.NewApp()
	w := test.NewWindow(nil)
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "data.sqlite")
	tabs, keys, ready := shell(w, app, cat, db, func(string) {}, true, false)
	waitDone(t, ready)
	wantKeys := []string{"dashboard", "pigeons", "breeding", "races", "contacts", "tree", "settings"}
	if len(keys) != len(wantKeys) {
		t.Fatalf("keys = %v, want %v", keys, wantKeys)
	}
	for i := range wantKeys {
		if keys[i] != wantKeys[i] {
			t.Fatalf("keys = %v, want %v", keys, wantKeys)
		}
	}
	want := cat.T("nav.races")
	found := false
	for _, item := range tabs.Items {
		if item.Text == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("tabs = %v, want %q", tabTexts(tabs), want)
	}
	if len(tabs.Items) != 7 {
		t.Fatalf("tabs = %v, want 7", tabTexts(tabs))
	}
	for _, removed := range []string{cat.T("nav.pedigree"), cat.T("nav.flyer")} {
		for _, item := range tabs.Items {
			if item.Text == removed {
				t.Fatalf("tabs = %v, document tab %q still present", tabTexts(tabs), removed)
			}
		}
	}
	for _, want := range []string{cat.T("nav.contacts"), cat.T("nav.family.tree"), cat.T("nav.breeding")} {
		found = false
		for _, item := range tabs.Items {
			if item.Text == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("tabs = %v, want %q", tabTexts(tabs), want)
		}
	}

	hiddenTabs, hiddenKeys, hiddenReady := shell(w, app, cat, db, func(string) {}, false, false)
	waitDone(t, hiddenReady)
	if len(hiddenKeys) != 6 || hiddenKeys[3] != "contacts" {
		t.Fatalf("hidden keys = %v", hiddenKeys)
	}
	if len(hiddenTabs.Items) != 6 {
		t.Fatalf("hidden tabs = %v, want 6", tabTexts(hiddenTabs))
	}
	for _, item := range hiddenTabs.Items {
		if item.Text == cat.T("nav.races") {
			t.Fatalf("hidden tabs = %v still contain races", tabTexts(hiddenTabs))
		}
	}
}

// Typical case: the grouped menu bar calls every real action.
func TestMainMenuGroups(t *testing.T) {
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	var backup, restore, imported, exported, folder, coi, colors, races, quit, pedigree, flyer, help, about int
	installMenu(w, cat, menuActions{
		Backup:          func() { backup++ },
		Restore:         func() { restore++ },
		Import:          func() { imported++ },
		Export:          func() { exported++ },
		DataFolder:      func() { folder++ },
		COICalculator:   func() { coi++ },
		ColorCalculator: func() { colors++ },
		ShowRaces:       true,
		ToggleRaces:     func() { races++ },
		Pedigree:        func() { pedigree++ },
		Flyer:           func() { flyer++ },
		Help:            func() { help++ },
		About:           func() { about++ },
		Quit:            func() { quit++ },
	}, false)
	menu := w.MainMenu()
	if menu == nil || len(menu.Items) != 5 {
		t.Fatalf("menu = %+v, want five groups", menu)
	}
	file := menu.Items[0]
	if len(file.Items) != 4 || !file.Items[2].IsSeparator {
		t.Fatalf("file items = %+v", file.Items)
	}
	file.Items[0].Action()
	file.Items[1].Action()
	file.Items[3].Action()
	view := menu.Items[1]
	if len(view.Items) != 1 || !view.Items[0].Checked {
		t.Fatalf("view = %+v", view.Items)
	}
	view.Items[0].Action()
	data := menu.Items[2]
	if len(data.Items) != 7 || !data.Items[2].IsSeparator || !data.Items[5].IsSeparator {
		t.Fatalf("data = %+v", data.Items)
	}
	data.Items[0].Action()
	data.Items[1].Action()
	data.Items[3].Action()
	data.Items[4].Action()
	data.Items[6].Action()
	menu.Items[3].Items[0].Action()
	menu.Items[3].Items[1].Action()
	helpMenu := menu.Items[4]
	if len(helpMenu.Items) != 3 || !helpMenu.Items[1].IsSeparator {
		t.Fatalf("help menu = %+v, want help, separator, about", helpMenu.Items)
	}
	for _, item := range helpMenu.Items {
		if item.Label == "GitHub" {
			t.Fatalf("GitHub entry must be removed: %+v", helpMenu.Items)
		}
	}
	helpMenu.Items[0].Action()
	helpMenu.Items[2].Action()
	if backup != 1 || restore != 1 || imported != 1 || exported != 1 || folder != 1 || coi != 1 || colors != 1 || races != 1 || quit != 1 || pedigree != 1 || flyer != 1 || help != 1 || about != 1 {
		t.Fatalf("actions backup=%d restore=%d imported=%d exported=%d folder=%d coi=%d colors=%d races=%d quit=%d pedigree=%d flyer=%d help=%d about=%d", backup, restore, imported, exported, folder, coi, colors, races, quit, pedigree, flyer, help, about)
	}
}

// The data folder uses the platform seam; a failed open is reported, not
// swallowed. The About box is left aligned with the application name as a
// repository link, and Help carries the complete user reference.
func TestHelpAndAboutContent(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	original := openExternal
	t.Cleanup(func() { openExternal = original })
	var opened string
	openExternal = func(target string) error { opened = target; return nil }
	openDataFolder(w, cat)
	if opened == "" {
		t.Fatal("data folder was not opened")
	}
	openExternal = func(string) error { return errors.New("no browser") }
	openDataFolder(w, cat)

	content := aboutContent(cat)
	link := findHyperlink(content)
	if link == nil || link.Text != cat.T("app.name") || link.URL == nil || link.URL.String() != githubURL {
		t.Fatalf("about link = %+v, want %s -> %s", link, cat.T("app.name"), githubURL)
	}
	if link.Alignment != fyne.TextAlignLeading {
		t.Fatalf("about link alignment = %v, want leading", link.Alignment)
	}
	labels := collectLabelTexts(content)
	if !labels[cat.T("menu.about.text")] || !labels[cat.T("menu.about.license")] {
		t.Fatalf("about labels = %v", labels)
	}
	description := findLabel(content, cat.T("menu.about.text"))
	if description == nil || description.Alignment != fyne.TextAlignLeading || description.Wrapping != fyne.TextWrapWord {
		t.Fatalf("description = %+v, want left-aligned wrapped label", description)
	}
	if description.Size().Width != aboutTextWidth || description.Size().Height <= 0 || description.Size().Width > 520 {
		t.Fatalf("description size = %v, want width %.0f inside the About dialog", description.Size(), aboutTextWidth)
	}
	if findImage(content) == nil {
		t.Fatal("about content is missing the embedded pigeon emblem")
	}
	for _, text := range []string{cat.Tf("menu.about.version", Version), cat.T("menu.about.license")} {
		label := findLabel(content, text)
		if label == nil || label.Alignment != fyne.TextAlignLeading {
			t.Fatalf("about label %q = %+v, want left aligned", text, label)
		}
	}
	help := cat.T("menu.help.text")
	for _, want := range []string{"ColumGoData", "Pai e Mãe", "Árvore", "Carregar", "Documentos > Panfleto", "Restaurar cópia", "Contactos"} {
		if !strings.Contains(help, want) {
			t.Fatalf("help missing %q", want)
		}
	}
	en := i18n.New("en")
	if !strings.Contains(en.T("menu.help.text"), "ColumGoData") || en.T("menu.about.license") == "" {
		t.Fatal("English help/about content is incomplete")
	}
}

func TestHelpRichTextFirstWordBoldAndSpacing(t *testing.T) {
	rich := helpRichText("ColumGo é local.\n\nPainel: mostra pombos.\n\nPombos: regista aves.")
	if rich.Wrapping != fyne.TextWrapWord {
		t.Fatalf("wrapping = %v, want word", rich.Wrapping)
	}
	if len(rich.Segments) != 8 {
		t.Fatalf("segments = %d, want 8", len(rich.Segments))
	}
	segment := func(index int) *widget.TextSegment {
		t.Helper()
		seg, ok := rich.Segments[index].(*widget.TextSegment)
		if !ok {
			t.Fatalf("segment %d has type %T", index, rich.Segments[index])
		}
		return seg
	}
	if first := segment(0); first.Text != "ColumGo" || !first.Style.TextStyle.Bold {
		t.Fatalf("first segment = %+v, want bold ColumGo", first)
	}
	if spacer := segment(2); spacer.Text != "\n\n" || spacer.Style.TextStyle.Bold {
		t.Fatalf("separator segment = %+v, want plain blank line", spacer)
	}
	if heading := segment(3); heading.Text != "Painel:" || !heading.Style.TextStyle.Bold {
		t.Fatalf("second paragraph heading = %+v, want bold Painel:", heading)
	}
	if body := segment(4); body.Text != " mostra pombos." || body.Style.TextStyle.Bold {
		t.Fatalf("second paragraph body = %+v, want plain text", body)
	}

	// Limit case: a single paragraph has no blank separator.
	single := helpRichText("Único parágrafo")
	if len(single.Segments) != 2 {
		t.Fatalf("single paragraph segments = %d, want 2", len(single.Segments))
	}
	// Degenerate case: blank input produces an empty rich text, without panicking.
	empty := helpRichText("\n \n")
	if len(empty.Segments) != 0 {
		t.Fatalf("empty help segments = %d, want 0", len(empty.Segments))
	}
}

func findImage(obj fyne.CanvasObject) *canvas.Image {
	if img, ok := obj.(*canvas.Image); ok {
		return img
	}
	if box, ok := obj.(*fyne.Container); ok {
		for _, child := range box.Objects {
			if found := findImage(child); found != nil {
				return found
			}
		}
	}
	return nil
}

func findLabel(obj fyne.CanvasObject, text string) *widget.Label {
	if label, ok := obj.(*widget.Label); ok && label.Text == text {
		return label
	}
	if box, ok := obj.(*fyne.Container); ok {
		for _, child := range box.Objects {
			if found := findLabel(child, text); found != nil {
				return found
			}
		}
	}
	return nil
}

func findHyperlink(obj fyne.CanvasObject) *widget.Hyperlink {
	if link, ok := obj.(*widget.Hyperlink); ok {
		return link
	}
	if box, ok := obj.(*fyne.Container); ok {
		for _, child := range box.Objects {
			if link := findHyperlink(child); link != nil {
				return link
			}
		}
	}
	return nil
}

func collectLabelTexts(obj fyne.CanvasObject) map[string]bool {
	out := map[string]bool{}
	if label, ok := obj.(*widget.Label); ok {
		out[label.Text] = true
	}
	if box, ok := obj.(*fyne.Container); ok {
		for _, child := range box.Objects {
			for text := range collectLabelTexts(child) {
				out[text] = true
			}
		}
	}
	return out
}

func tabTexts(tabs *container.AppTabs) []string {
	labels := make([]string, 0, len(tabs.Items))
	for _, item := range tabs.Items {
		labels = append(labels, item.Text)
	}
	return labels
}

func waitDone(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the GUI worker")
	}
}

// Typical case: toggling simple mode asks for exactly one rebuild; the fresh
// settings tab must not fire the handler again while it restores its state.
func TestSimpleModeToggleRebuildsOnce(t *testing.T) {
	a := test.NewApp()
	prefs := a.Preferences()
	prefs.SetBool(prefSimpleMode, false)
	cat := i18n.New("pt-PT")
	rebuilds := 0
	var view fyne.CanvasObject
	var rebuild func()
	rebuild = func() {
		rebuilds++
		if rebuilds > 3 {
			return
		}
		view = settingsTab(test.NewWindow(nil), a, cat, filepath.Join(t.TempDir(), "settings.sqlite"), nil, rebuild)
	}
	view = settingsTab(test.NewWindow(nil), a, cat, filepath.Join(t.TempDir(), "settings.sqlite"), nil, rebuild)
	check := findSimpleCheck(view)
	if check == nil {
		t.Fatal("settings tab has no simple mode check")
	}
	check.SetChecked(true)
	if rebuilds != 1 {
		t.Fatalf("rebuilds = %d, want 1", rebuilds)
	}
	if !prefs.Bool(prefSimpleMode) {
		t.Fatal("simple mode preference was not stored")
	}
}

func findSimpleCheck(obj fyne.CanvasObject) *widget.Check {
	switch o := obj.(type) {
	case *widget.Check:
		return o
	case *widget.Form:
		for _, item := range o.Items {
			if found := findSimpleCheck(item.Widget); found != nil {
				return found
			}
		}
	case *fyne.Container:
		for _, child := range o.Objects {
			if found := findSimpleCheck(child); found != nil {
				return found
			}
		}
	}
	return nil
}

// Typical case: the default theme is light. Limit case: an unknown stored
// value also falls back to light.
func TestThemeDefaultIsLight(t *testing.T) {
	a := test.NewApp()
	applyTheme(a, a.Preferences())
	if a.Settings().Theme() != themeForName(themeLight) {
		t.Fatal("default theme is not light")
	}
	a.Preferences().SetString(prefTheme, "unknown")
	applyTheme(a, a.Preferences())
	if a.Settings().Theme() != themeForName(themeLight) {
		t.Fatal("unknown theme did not fall back to light")
	}
}

// Typical case: the selector writes the preference and applies dark. Limit
// case: a fresh app with the same preference starts dark, as after a restart.
func TestThemeChoicePersisted(t *testing.T) {
	a := test.NewApp()
	cat := i18n.New("pt-PT")
	sel := themeSelect(a, cat)
	sel.OnChanged(cat.T("settings.theme.dark"))
	if got := a.Preferences().String(prefTheme); got != themeDark {
		t.Fatalf("stored theme = %q, want %q", got, themeDark)
	}
	if a.Settings().Theme() != themeForName(themeDark) {
		t.Fatal("dark theme was not applied")
	}
	restarted := test.NewApp()
	restarted.Preferences().SetString(prefTheme, a.Preferences().String(prefTheme))
	applyTheme(restarted, restarted.Preferences())
	if restarted.Settings().Theme() != themeForName(themeDark) {
		t.Fatal("dark theme did not survive a restart")
	}
}
