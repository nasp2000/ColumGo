// SPDX-License-Identifier: MIT

package main

import (
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/nasp2000/columgo/internal/i18n"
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
	if len(tabs.Items) != 5 {
		t.Fatalf("tabs = %d, want 5", len(tabs.Items))
	}
}

func tabTexts(tabs *container.AppTabs) []string {
	labels := make([]string, 0, len(tabs.Items))
	for _, item := range tabs.Items {
		labels = append(labels, item.Text)
	}
	return labels
}
