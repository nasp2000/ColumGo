// SPDX-License-Identifier: MIT

package main

import (
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// The window must expose the Concursos tab built by internal/ui. The tab is
// created with a temporary database, so no real data is touched.
func TestShellIncludesRacesTab(t *testing.T) {
	app := test.NewApp()
	w := test.NewWindow(nil)
	content := shell(w, app, i18n.New("pt-PT"),
		filepath.Join(t.TempDir(), "data.sqlite"), func(string) {})
	tabs, ok := content.(*container.AppTabs)
	if !ok {
		t.Fatalf("shell content = %T, want AppTabs", content)
	}
	cat := i18n.New("pt-PT")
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
	if len(tabs.Items) != 8 {
		t.Fatalf("tabs = %d, want 8", len(tabs.Items))
	}
	for _, want := range []string{cat.T("nav.flyer"), cat.T("nav.contacts"), cat.T("nav.family.tree")} {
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
func TestSamplesMenu(t *testing.T) {
	w := test.NewWindow(nil)
	called := 0
	installMenu(w, i18n.New("pt-PT"), func() { called++ })
	menu := w.MainMenu()
	if menu == nil || len(menu.Items) != 1 || len(menu.Items[0].Items) != 1 {
		t.Fatalf("menu = %+v, want one item", menu)
	}
	menu.Items[0].Items[0].Action()
	if called != 1 {
		t.Fatalf("sample action called %d times, want 1", called)
	}
}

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
