// SPDX-License-Identifier: MIT

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// selectRing drives the same path as clicking the row in the left list.
func selectRing(t *testing.T, v *FamilyTreeView, ring string) {
	t.Helper()
	waitDone(t, v.selectRing(ring))
}

// Typical case: the left list holds every stored bird, the first one is
// selected from the store and four generations are shown.
func TestFamilyTreeViewTypical(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	v := familyTreeTab(w, cat, seededDB(t))
	waitDone(t, v.boot)
	if got := len(v.subjects); got != 20 {
		t.Fatalf("list rows = %d, want 20", got)
	}
	if len(v.labels) != 20 || !strings.Contains(v.labels[0], "POR") {
		t.Fatalf("labels = %v", v.labels)
	}
	if v.subject == "" || v.data == nil || len(v.data.Entries) == 0 || v.data.Generations != 4 {
		t.Fatalf("subject = %q, tree data = %+v", v.subject, v.data)
	}
	if got := len(v.childUIDs("")); got != 4 {
		t.Fatalf("generation groups = %d, want 4", got)
	}
	if !v.isBranch("g1") || v.isBranch("bird:abc") {
		t.Fatal("branch detection failed")
	}
	if got := v.nodeText("g1"); got != cat.Tf("tree.generation", 1) {
		t.Fatalf("group label = %q", got)
	}
	first := v.data.Entries[0]
	uid := "bird:" + first.ID
	if got := v.nodeText(uid); !strings.Contains(got, first.Ring) {
		t.Fatalf("entry label = %q", got)
	}
	v.Tree.Select(widget.TreeNodeID(uid))
	if !strings.Contains(v.Selected.Text, first.Ring) {
		t.Fatalf("selected label = %q", v.Selected.Text)
	}
	if v.Message.Text != cat.Tf("tree.loaded", len(v.data.Entries)) {
		t.Fatalf("loaded message = %q", v.Message.Text)
	}
	if !strings.Contains(v.Header.Text, "0.") {
		t.Fatalf("COI header = %q", v.Header.Text)
	}
	// The node template is as wide as the widest stored label, so the tree
	// does not clip a full ring to an empty placeholder.
	if len([]rune(v.createNode(true).(*widget.Label).Text)) < len([]rune(v.labels[0])) {
		t.Fatalf("template %q is narrower than %q", v.createNode(true).(*widget.Label).Text, v.labels[0])
	}
}

// Limit case: three generations shrink the list tree, descendants use the
// other direction, and the choice survives a new view on the same database.
func TestFamilyTreeViewLimits(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	db := seededDB(t)
	v := familyTreeTab(w, cat, db)
	waitDone(t, v.boot)
	selectRing(t, v, "POR 2024 1234567")
	v.Generations.SetSelectedIndex(0)
	v.Direction.SetSelectedIndex(1)
	waitDone(t, v.load())
	if got := len(v.childUIDs("")); got != 3 {
		t.Fatalf("generation groups = %d, want 3", got)
	}
	if v.data.Direction != service.TreeDescending {
		t.Fatalf("direction = %q", v.data.Direction)
	}

	prefs, err := service.LoadTreePrefs(db)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.Ring != "POR 2024 1234567" || prefs.Direction != service.TreeDescending || prefs.Generations != 3 {
		t.Fatalf("stored prefs = %+v", prefs)
	}

	restarted := familyTreeTab(w, cat, db)
	waitDone(t, restarted.boot)
	if restarted.subject != prefs.Ring || restarted.direction() != prefs.Direction || restarted.generations() != 3 {
		t.Fatalf("restored subject=%q direction=%q generations=%d",
			restarted.subject, restarted.direction(), restarted.generations())
	}

	single := filepath.Join(t.TempDir(), "single.sqlite")
	s, err := store.Open(single)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 2024 9999999", Sex: "M"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	empty := familyTreeTab(w, cat, single)
	waitDone(t, empty.boot)
	if len(empty.data.Entries) != 0 || empty.Message.Text != cat.T("tree.empty") {
		t.Fatalf("empty tree = %+v, message = %q", empty.data, empty.Message.Text)
	}
}

// Invalid case: no subject explains what to select, and a ring that is no
// longer stored surfaces the translated store rejection without replacing data.
func TestFamilyTreeViewInvalid(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	v := familyTreeTab(w, cat, seededDB(t))
	waitDone(t, v.boot)
	selectRing(t, v, "POR 2024 1234567")
	previous := v.data
	v.subject = "POR 2024 0000000"
	waitDone(t, v.load())
	if v.Message.Text != cat.T("store.pigeon.missing") || v.data != previous {
		t.Fatalf("message = %q, data replaced = %v", v.Message.Text, v.data != previous)
	}

	empty := familyTreeTab(w, cat, filepath.Join(t.TempDir(), "empty.sqlite"))
	waitDone(t, empty.boot)
	if len(empty.labels) != 0 {
		t.Fatalf("labels = %v", empty.labels)
	}
	if empty.Message.Text != cat.T("tree.select.required") {
		t.Fatalf("message = %q", empty.Message.Text)
	}
}

// Typical drag case: releasing a dragged list row over the tree opens that
// bird. Limit case: releasing away from the tree changes nothing.
func TestFamilyTreeViewDragPersists(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	db := seededDB(t)
	v := familyTreeTab(w, cat, db)
	waitDone(t, v.boot)
	selectRing(t, v, "POR 2024 1234567")
	before := v.subject
	row := 0
	for i := range v.subjects {
		if v.subjects[i].Ring != before {
			row = i
			break
		}
	}
	if row < 0 || v.subjects[row].Ring == before {
		t.Fatal("need a different second subject")
	}
	v.Tree.Resize(fyne.NewSize(640, 480))
	origin := fyne.CurrentApp().Driver().AbsolutePositionForObject(v.Tree)

	item := &treeRow{Label: widget.NewLabel(v.labels[row]), view: v, ring: v.subjects[row].Ring}
	item.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{
		AbsolutePosition: origin.Add(fyne.NewPos(4, 4)),
	}})
	item.DragEnd()
	waitDone(t, v.ready)
	if v.subject != v.subjects[row].Ring {
		t.Fatalf("drop subject = %q, want %q", v.subject, v.subjects[row].Ring)
	}
	prefs, err := service.LoadTreePrefs(db)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.Ring != v.subjects[row].Ring {
		t.Fatalf("stored ring = %q, want %q", prefs.Ring, v.subjects[row].Ring)
	}

	second := v.subject
	item.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{
		AbsolutePosition: origin.Add(fyne.NewPos(-40, -40)),
	}})
	item.DragEnd()
	if v.subject != second {
		t.Fatalf("release outside changed subject to %q", v.subject)
	}
}

// A list row must offer the drag interface that the desktop driver looks for.
func TestTreeListItemIsDraggable(t *testing.T) {
	var item fyne.CanvasObject = &treeRow{Label: widget.NewLabel("")}
	if _, ok := item.(fyne.Draggable); !ok {
		t.Fatalf("%T is not draggable", item)
	}
}

// Typical case: the search narrows the list. Limit case: no match empties it;
// clearing the query brings every stored bird back.
func TestFamilyTreeViewSearch(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	v := familyTreeTab(w, cat, seededDB(t))
	waitDone(t, v.boot)
	before := len(v.subjects)

	v.Search.SetText("Alcance")
	waitDone(t, v.search("Alcance"))
	if len(v.subjects) != 1 || !strings.Contains(v.labels[0], "Alcance") {
		t.Fatalf("search rows = %v", v.labels)
	}
	v.Search.SetText("sem-resultado")
	waitDone(t, v.search("sem-resultado"))
	if len(v.subjects) != 0 {
		t.Fatalf("empty search rows = %v", v.labels)
	}
	v.Search.SetText("")
	waitDone(t, v.search(""))
	if len(v.subjects) != before {
		t.Fatalf("cleared search rows = %d, want %d", len(v.subjects), before)
	}
}
