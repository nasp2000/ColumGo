// SPDX-License-Identifier: MIT

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

func chooseSubject(t *testing.T, v *FamilyTreeView, ring string) {
	t.Helper()
	for _, label := range v.Subject.Options {
		if strings.HasPrefix(label, ring) {
			v.Subject.SetSelected(label)
			return
		}
	}
	t.Fatalf("subject %q not offered in %v", ring, v.Subject.Options)
}

// Typical case: the tree reads real ancestors, offers four generation groups
// and shows the selected entry with its stored ring.
func TestFamilyTreeViewTypical(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	v := familyTreeTab(w, cat, seededDB(t))
	waitDone(t, v.refreshSubjects())
	if len(v.Subject.Options) != 20 {
		t.Fatalf("subjects = %d, want 20", len(v.Subject.Options))
	}
	chooseSubject(t, v, "POR 2024 1234567")
	v.Direction.SetSelectedIndex(0)
	v.Generations.SetSelectedIndex(1)
	waitDone(t, v.load())
	if v.data == nil || len(v.data.Entries) == 0 || v.data.Generations != 4 {
		t.Fatalf("tree data = %+v", v.data)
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
	if !strings.Contains(v.Message.Text, "4") {
		t.Fatalf("loaded message = %q", v.Message.Text)
	}
	if !strings.Contains(v.Header.Text, "0.") {
		t.Fatalf("COI header = %q", v.Header.Text)
	}
}

// Limit case: three generations shrink the tree, descendants use the other
// direction, and an isolated bird offers an empty tree.
func TestFamilyTreeViewLimits(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	v := familyTreeTab(w, cat, seededDB(t))
	waitDone(t, v.refreshSubjects())
	chooseSubject(t, v, "POR 2024 1234567")
	v.Generations.SetSelectedIndex(0)
	waitDone(t, v.load())
	if got := len(v.childUIDs("")); got != 3 {
		t.Fatalf("generation groups = %d, want 3", got)
	}
	v.Direction.SetSelectedIndex(1)
	waitDone(t, v.load())
	if v.data.Direction != service.TreeDescending {
		t.Fatalf("direction = %q", v.data.Direction)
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
	waitDone(t, empty.refreshSubjects())
	chooseSubject(t, empty, "POR 2024 9999999")
	waitDone(t, empty.load())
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
	empty := familyTreeTab(w, cat, filepath.Join(t.TempDir(), "empty.sqlite"))
	waitDone(t, empty.refreshSubjects())
	if len(empty.Subject.Options) != 0 {
		t.Fatalf("subjects = %v", empty.Subject.Options)
	}
	waitDone(t, empty.load())
	if empty.Message.Text != cat.T("tree.select.required") {
		t.Fatalf("message = %q", empty.Message.Text)
	}

	v := familyTreeTab(w, cat, seededDB(t))
	waitDone(t, v.refreshSubjects())
	chooseSubject(t, v, "POR 2024 1234567")
	waitDone(t, v.load())
	previous := v.data
	v.byLabel[v.Subject.Selected] = "POR 2024 0000000"
	waitDone(t, v.load())
	if v.Message.Text != cat.T("store.pigeon.missing") || v.data != previous {
		t.Fatalf("message = %q, data replaced = %v", v.Message.Text, v.data != previous)
	}
}
