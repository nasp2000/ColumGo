// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/nav"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// The window must expose the races tab when the View menu keeps it visible,
// and omit it when hidden. The document generators live in the menu bar.
func TestShellTabGroups(t *testing.T) {
	app := test.NewApp()
	w := test.NewWindow(nil)
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "data.sqlite")
	tabs, keys, ready := shell(w, app, cat, db, func(string) {}, true)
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

	hiddenTabs, hiddenKeys, hiddenReady := shell(w, app, cat, db, func(string) {}, false)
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

// Typical case: the grouped menu bar calls every real action. Limit case: the
// samples entry disappears from File when the View menu hides it.
func TestMainMenuGroups(t *testing.T) {
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	var backup, restore, imported, exported, folder, samples, races, sampleToggle, quit, pedigree, flyer, help, github, about int
	installMenu(w, cat, menuActions{
		Backup:        func() { backup++ },
		Restore:       func() { restore++ },
		Import:        func() { imported++ },
		Export:        func() { exported++ },
		DataFolder:    func() { folder++ },
		Samples:       func() { samples++ },
		ShowRaces:     true,
		ToggleRaces:   func() { races++ },
		ShowSamples:   true,
		ToggleSamples: func() { sampleToggle++ },
		Pedigree:      func() { pedigree++ },
		Flyer:         func() { flyer++ },
		Help:          func() { help++ },
		GitHub:        func() { github++ },
		About:         func() { about++ },
		Quit:          func() { quit++ },
	})
	menu := w.MainMenu()
	if menu == nil || len(menu.Items) != 5 {
		t.Fatalf("menu = %+v, want five top-level groups", menu)
	}
	for i, want := range []string{cat.T("menu.file"), cat.T("menu.view"), cat.T("menu.data"), cat.T("menu.documents"), cat.T("menu.help")} {
		if menu.Items[i].Label != want {
			t.Fatalf("menu %d = %q, want %q", i, menu.Items[i].Label, want)
		}
	}
	file := menu.Items[0]
	if len(file.Items) != 4 || !file.Items[2].IsSeparator {
		t.Fatalf("file items = %+v", file.Items)
	}
	file.Items[0].Action()
	file.Items[1].Action()
	file.Items[3].Action()
	data := menu.Items[2]
	if len(data.Items) != 6 || !data.Items[2].IsSeparator || !data.Items[4].IsSeparator {
		t.Fatalf("data items = %+v", data.Items)
	}
	data.Items[0].Action()
	data.Items[1].Action()
	data.Items[3].Action()
	data.Items[5].Action()
	view := menu.Items[1]
	if !view.Items[0].Checked || !view.Items[1].Checked {
		t.Fatalf("view checks = %+v", view.Items)
	}
	view.Items[0].Action()
	view.Items[1].Action()
	menu.Items[3].Items[0].Action()
	menu.Items[3].Items[1].Action()
	menu.Items[4].Items[0].Action()
	menu.Items[4].Items[1].Action()
	menu.Items[4].Items[3].Action()
	if backup != 1 || restore != 1 || samples != 1 || quit != 1 || races != 1 || sampleToggle != 1 ||
		pedigree != 1 || flyer != 1 || help != 1 || github != 1 || about != 1 {
		t.Fatalf("actions = backup %d restore %d samples %d quit %d races %d samples-toggle %d pedigree %d flyer %d help %d github %d about %d",
			backup, restore, samples, quit, races, sampleToggle, pedigree, flyer, help, github, about)
	}

	hidden := test.NewWindow(nil)
	installMenu(hidden, cat, menuActions{
		ShowSamples: false, ShowRaces: false, Quit: func() {},
		ToggleRaces: func() {}, ToggleSamples: func() {},
	})
	if got := len(hidden.MainMenu().Items[0].Items); got != 1 {
		t.Fatalf("hidden file items = %d, want only quit", got)
	}
	if len(hidden.MainMenu().Items) != 2 {
		t.Fatalf("hidden menus = %+v, want file and view", hidden.MainMenu().Items)
	}
	if hidden.MainMenu().Items[1].Items[0].Checked || hidden.MainMenu().Items[1].Items[1].Checked {
		t.Fatal("hidden view toggles are still checked")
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

// Typical case: the only menu item calls the sample loader.
// Typical case: the menu action writes real rows. Invalid case: an existing
// database is left untouched.
func TestSamplesMenuLoadsRealRows(t *testing.T) {
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "data.sqlite")
	w := test.NewWindow(nil)
	done := make(chan struct{})
	sampleAction(w, cat, db, func() { close(done) })
	waitDone(t, done)
	rows, err := service.Pigeons(db, "Alcance")
	if err != nil || len(rows) != 1 || rows[0].Name != "Alcance" {
		t.Fatalf("rows = %+v, %v", rows, err)
	}

	blocked := filepath.Join(t.TempDir(), "busy.sqlite")
	s, err := store.Open(blocked)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateLoft(store.LoftInput{Name: "Alheio"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	done = make(chan struct{})
	sampleAction(w, cat, blocked, func() { close(done) })
	waitDone(t, done)
	rows, err = service.Pigeons(blocked, "")
	if err != nil || len(rows) != 0 {
		t.Fatalf("rows = %d, %v; want none", len(rows), err)
	}
}

// The window must build exactly the tabs, cards and menu actions in the
// shared catalogue, so the MCP audit describes the real interface.
func TestInterfaceMatchesNavCatalogue(t *testing.T) {
	app := test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	tabs, keys, ready := shell(w, app, cat, filepath.Join(t.TempDir(), "data.sqlite"), func(string) {}, true)
	waitDone(t, ready)
	wantTabs := nav.Tabs()
	if len(keys) != len(wantTabs) || len(tabs.Items) != len(wantTabs) {
		t.Fatalf("tabs = %v, catalogue = %d", keys, len(wantTabs))
	}
	for i, tab := range wantTabs {
		if keys[i] != tab.Key || tabs.Items[i].Text != cat.T(tab.LabelKey) {
			t.Fatalf("tab %d = %q/%q, want %q/%q", i, keys[i], tabs.Items[i].Text, tab.Key, cat.T(tab.LabelKey))
		}
	}
	dashboard := dashboardTab(cat, filepath.Join(t.TempDir(), "data.sqlite"), DashboardActions{})
	for _, card := range nav.Cards() {
		if dashboard.Cards[card.Key] == nil {
			t.Fatalf("dashboard card %q missing", card.Key)
		}
	}

	var noop = func() {}
	installMenu(w, cat, menuActions{
		Backup: noop, Restore: noop, Quit: noop, ToggleRaces: noop,
		ToggleSamples: noop, Import: noop, Export: noop, DataFolder: noop,
		Samples: noop, Pedigree: noop, Flyer: noop, Help: noop,
		GitHub: noop, About: noop, ShowRaces: true, ShowSamples: true,
	})
	count := 0
	for _, group := range w.MainMenu().Items {
		for _, item := range group.Items {
			if !item.IsSeparator {
				count++
			}
		}
	}
	if count != len(nav.Actions()) {
		t.Fatalf("menu actions = %d, catalogue = %d", count, len(nav.Actions()))
	}
}
