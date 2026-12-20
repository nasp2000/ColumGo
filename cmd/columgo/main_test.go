// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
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
	var backup, restore, imported, exported, folder, races, quit, pedigree, flyer, help, github, about int
	installMenu(w, cat, menuActions{
		Backup:      func() { backup++ },
		Restore:     func() { restore++ },
		Import:      func() { imported++ },
		Export:      func() { exported++ },
		DataFolder:  func() { folder++ },
		ShowRaces:   true,
		ToggleRaces: func() { races++ },
		Pedigree:    func() { pedigree++ },
		Flyer:       func() { flyer++ },
		Help:        func() { help++ },
		GitHub:      func() { github++ },
		About:       func() { about++ },
		Quit:        func() { quit++ },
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
	if len(data.Items) != 4 || !data.Items[2].IsSeparator {
		t.Fatalf("data = %+v", data.Items)
	}
	data.Items[0].Action()
	data.Items[1].Action()
	data.Items[3].Action()
	menu.Items[3].Items[0].Action()
	menu.Items[3].Items[1].Action()
	menu.Items[4].Items[0].Action()
	menu.Items[4].Items[1].Action()
	menu.Items[4].Items[3].Action()
	if backup != 1 || restore != 1 || imported != 1 || exported != 1 || folder != 1 || races != 1 || quit != 1 || pedigree != 1 || flyer != 1 || help != 1 || github != 1 || about != 1 {
		t.Fatalf("actions backup=%d restore=%d imported=%d exported=%d folder=%d races=%d quit=%d pedigree=%d flyer=%d help=%d github=%d about=%d", backup, restore, imported, exported, folder, races, quit, pedigree, flyer, help, github, about)
	}
}

// The About/Help group opens the help text and the repository link through
// the platform seam; a failed open is reported, not swallowed.
func TestHelpAndGitHubActions(t *testing.T) {
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	original := openExternal
	t.Cleanup(func() { openExternal = original })
	var opened string
	openExternal = func(target string) error { opened = target; return nil }
	openGitHub(w, cat)
	if opened != githubURL {
		t.Fatalf("opened %q, want %q", opened, githubURL)
	}
	openExternal = func(string) error { return errors.New("no browser") }
	openGitHub(w, cat)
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
		view = settingsTab(test.NewWindow(nil), a, cat, nil, rebuild)
	}
	view = settingsTab(test.NewWindow(nil), a, cat, nil, rebuild)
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
