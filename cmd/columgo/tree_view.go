// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// treeGenerations are the only values the interface offers: the store accepts
// no other generation count.
var treeGenerations = []int{3, 4, 5, 6}

// FamilyTreeView shows 3 to 6 real generations from internal/store with an
// expandable tree and a selection label.
type FamilyTreeView struct {
	Content     fyne.CanvasObject
	Subject     *widget.Select
	Direction   *widget.Select
	Generations *widget.Select
	Tree        *widget.Tree
	Header      *widget.Label
	Selected    *widget.Label
	Message     *widget.Label
	Load        *widget.Button

	w        fyne.Window
	cat      *i18n.Catalog
	dbPath   string
	subjects []store.Pigeon
	byLabel  map[string]string
	data     *service.FamilyTreeData
}

func familyTreeTab(w fyne.Window, cat *i18n.Catalog, dbPath string) *FamilyTreeView {
	v := &FamilyTreeView{
		w: w, cat: cat, dbPath: dbPath, byLabel: map[string]string{},
	}
	v.Subject = widget.NewSelect([]string{}, func(string) {})
	v.Direction = widget.NewSelect([]string{
		cat.T("tree.direction.asc"), cat.T("tree.direction.desc"),
	}, func(string) {})
	v.Direction.SetSelectedIndex(0)
	v.Generations = widget.NewSelect([]string{"3", "4", "5", "6"}, func(string) {})
	for i, n := range treeGenerations {
		if n == store.DefaultTreeGenerations {
			v.Generations.SetSelectedIndex(i)
		}
	}
	v.Header = widget.NewLabel("")
	v.Selected = widget.NewLabel("")
	v.Message = widget.NewLabel("")
	v.Message.Wrapping = fyne.TextWrapWord
	v.Tree = widget.NewTree(v.childUIDs, v.isBranch, v.createNode, v.updateNode)
	v.Tree.OnSelected = func(uid widget.TreeNodeID) {
		if text := v.nodeText(uid); text != "" {
			v.Selected.SetText(v.cat.Tf("tree.selected", text))
		}
	}
	v.Load = widget.NewButtonWithIcon(cat.T("tree.load"), theme.VisibilityIcon(), func() { v.load() })

	title := widget.NewLabelWithStyle(cat.T("tree.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	controls := widget.NewForm(
		widget.NewFormItem(cat.T("tree.subject"), v.Subject),
		widget.NewFormItem(cat.T("tree.direction"), v.Direction),
		widget.NewFormItem(cat.T("tree.generations"), v.Generations),
	)
	info := container.NewVBox(v.Header, v.Selected, v.Message)
	top := container.NewVBox(title, controls, container.NewHBox(v.Load), info, widget.NewSeparator())
	v.Content = container.NewPadded(container.NewBorder(top, nil, nil, nil, v.Tree))
	v.refreshSubjects()
	return v
}

func (v *FamilyTreeView) direction() string {
	if v.Direction.SelectedIndex() == 1 {
		return service.TreeDescending
	}
	return service.TreeAscending
}

func (v *FamilyTreeView) generations() int {
	index := v.Generations.SelectedIndex()
	if index < 0 || index >= len(treeGenerations) {
		return store.DefaultTreeGenerations
	}
	return treeGenerations[index]
}

// refreshSubjects reads the bird list from the store and fills the selector.
func (v *FamilyTreeView) refreshSubjects() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		rows, err := service.Pigeons(v.dbPath, "")
		fyne.Do(func() {
			if err == nil {
				v.subjects = rows
				v.byLabel = make(map[string]string, len(rows))
				labels := make([]string, 0, len(rows))
				for _, bird := range rows {
					label := service.PigeonLabel(bird)
					labels = append(labels, label)
					v.byLabel[label] = bird.Ring
				}
				v.Subject.Options = labels
				v.Subject.Refresh()
			}
			close(done)
		})
	}()
	return done
}

// load reads the chosen generation window and replaces the displayed tree.
func (v *FamilyTreeView) load() <-chan struct{} {
	done := make(chan struct{})
	label := v.Subject.Selected
	ring := v.byLabel[label]
	if ring == "" {
		v.Message.SetText(v.cat.T("tree.select.required"))
		close(done)
		return done
	}
	direction := v.direction()
	generations := v.generations()
	go func() {
		data, err := service.FamilyTree(v.dbPath, ring, direction, generations)
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.data = data
				v.Tree.Refresh()
				v.Tree.OpenAllBranches()
				if len(data.Entries) == 0 {
					v.Message.SetText(v.cat.T("tree.empty"))
				} else {
					v.Message.SetText(v.cat.Tf("tree.loaded", len(data.Entries)))
				}
				v.Header.SetText(v.cat.Tf("tree.coi", data.COI))
				v.Selected.SetText("")
			}
			close(done)
		})
	}()
	return done
}

func (v *FamilyTreeView) showError(err error) {
	v.Message.SetText(service.ErrorText(v.cat, err))
	dialog.ShowError(errors.New(service.ErrorText(v.cat, err)), v.w)
}

func (v *FamilyTreeView) childUIDs(uid widget.TreeNodeID) []widget.TreeNodeID {
	if v.data == nil {
		return nil
	}
	if uid == "" {
		out := make([]widget.TreeNodeID, 0, v.data.Generations)
		for generation := 1; generation <= v.data.Generations; generation++ {
			out = append(out, "g"+strconv.Itoa(generation))
		}
		return out
	}
	if !strings.HasPrefix(uid, "g") {
		return nil
	}
	generation, err := strconv.Atoi(strings.TrimPrefix(uid, "g"))
	if err != nil {
		return nil
	}
	out := []widget.TreeNodeID{}
	for _, entry := range v.data.Entries {
		if entry.Generation == generation {
			out = append(out, "bird:"+entry.ID)
		}
	}
	return out
}

func (v *FamilyTreeView) isBranch(uid widget.TreeNodeID) bool {
	return uid == "" || strings.HasPrefix(uid, "g")
}

func (v *FamilyTreeView) createNode(bool) fyne.CanvasObject {
	return widget.NewLabel("")
}

func (v *FamilyTreeView) updateNode(uid widget.TreeNodeID, branch bool, o fyne.CanvasObject) {
	o.(*widget.Label).SetText(v.nodeText(uid))
}

// nodeText is shared by the tree renderer and the selection label so both show
// the same stored ring and name.
func (v *FamilyTreeView) nodeText(uid widget.TreeNodeID) string {
	if v.data == nil {
		return ""
	}
	if strings.HasPrefix(uid, "g") {
		generation, err := strconv.Atoi(strings.TrimPrefix(uid, "g"))
		if err == nil {
			return v.cat.Tf("tree.generation", generation)
		}
		return ""
	}
	id := strings.TrimPrefix(uid, "bird:")
	for _, entry := range v.data.Entries {
		if entry.ID == id {
			text := entry.Ring
			if entry.Name != "" {
				text += " — " + entry.Name
			}
			return text
		}
	}
	return ""
}
