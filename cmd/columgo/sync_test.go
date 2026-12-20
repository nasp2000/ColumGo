// SPDX-License-Identifier: MIT

package main

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// Typical case: saving the first pigeon in an empty loft refreshes the
// dashboard counters, the breeding selectors and the family tree, including
// the tree's parent/child graph. Invalid case: a rejected save notifies none
// of them.
func TestPigeonChangeRefreshesOtherTabs(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "loft.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateLoft(store.LoftInput{Name: "Norte"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	tree := familyTreeTab(test.NewWindow(nil), cat, db)
	waitDone(t, tree.boot)
	breeding := breedingTab(test.NewWindow(nil), cat, db)
	waitDone(t, breeding.boot)
	dashboard := dashboardTab(cat, db, DashboardActions{})
	waitDone(t, dashboard.boot)
	if len(tree.subjects) != 0 || len(breeding.birds) != 0 || dashboard.Total.Text != "0" {
		t.Fatalf("initial empty state: tree=%d breeding=%d total=%q",
			len(tree.subjects), len(breeding.birds), dashboard.Total.Text)
	}

	changed := 0
	view := pigeonsTab(test.NewWindow(nil), cat, db, PigeonActions{Changed: func() {
		changed++
		refreshPigeonViews(dashboard, breeding, tree)
	}})
	waitDone(t, view.boot)
	waitDone(t, view.save())
	if changed != 0 {
		t.Fatalf("invalid save notified %d times", changed)
	}

	view.Ring.SetText("POR 24 9100001")
	view.Name.SetText("Alça")
	waitDone(t, view.save())
	if changed != 1 {
		t.Fatalf("save notified %d times, want 1", changed)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if len(tree.subjects) == 1 && len(breeding.birds) == 1 &&
			dashboard.Total.Text == "1" && tree.data != nil &&
			tree.data.Subject != nil && tree.data.Subject.Name == "Alça" &&
			tree.graphData != nil && len(tree.graphData.Nodes) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(tree.subjects) != 1 || len(breeding.birds) != 1 || dashboard.Total.Text != "1" ||
		tree.data == nil || tree.data.Subject == nil || tree.data.Subject.Name != "Alça" ||
		tree.graphData == nil || len(tree.graphData.Nodes) != 1 {
		t.Fatalf("not refreshed: tree subjects=%d msg=%q data=%+v graph=%+v breeding birds=%d total=%q",
			len(tree.subjects), tree.Message.Text, tree.data, tree.graphData, len(breeding.birds), dashboard.Total.Text)
	}
	if len(breeding.Cock.Options) != 1 || breeding.Cock.Options[0] != service.PigeonLabel(breeding.birds[0]) {
		t.Fatalf("breeding options = %v", breeding.Cock.Options)
	}
	if tree.graphData == nil || len(tree.graphData.Nodes) != 1 {
		t.Fatalf("tree graph = %+v", tree.graphData)
	}
}

// Typical case: the Documents > Flyer wizard's preview button renders the A4
// model for the chosen bird without writing a file. Limit case: unknown
// generation text falls back to 0 instead of failing.
func TestFlyerViewPreview(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	view := flyerTab(test.NewWindow(nil), cat, seededDB(t))
	waitDone(t, view.refresh())
	view.Subject.SetSelectedIndex(0)
	view.Generations.SetSelected("4")
	shots := make(chan *image.RGBA, 1)
	view.previewShown = func(img *image.RGBA) { shots <- img }
	if got := flyerGenerations("999"); got != 0 {
		t.Fatalf("unknown generations = %d, want 0", got)
	}
	if got := flyerGenerations("3"); got != 3 || flyerGenerations("4") != 4 || flyerGenerations("") != 0 {
		t.Fatal("generation mapping is wrong")
	}
	view.preview()
	select {
	case img := <-shots:
		if img.Bounds().Dx() != 420 || img.Bounds().Dy() != 594 || !previewHasInk(img) {
			t.Fatalf("flyer preview bounds=%v ink=%v", img.Bounds(), previewHasInk(img))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the flyer preview")
	}
}
