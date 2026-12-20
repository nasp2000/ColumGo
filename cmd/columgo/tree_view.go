// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"image"
	"strconv"
	"strings"
	"sync/atomic"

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

// FamilyTreeView is the master-detail tree: the full stored list on the left
// and the generations of the chosen bird on the right. Dragging a ring from
// the list onto the tree opens that bird's ancestors or descendants, and the
// choice is stored so the tree is already filled on the next start.
type FamilyTreeView struct {
	Content     fyne.CanvasObject
	Rows        *fyne.Container
	Direction   *widget.Select
	Generations *widget.Select
	Tree        *widget.Tree
	Graph       *treeGraph
	Header      *widget.Label
	Selected    *widget.Label
	Message     *widget.Label
	Load        *tipButton
	Search      *widget.Entry

	w         fyne.Window
	cat       *i18n.Catalog
	dbPath    string
	subjects  []store.Pigeon
	labels    []string
	data      *service.FamilyTreeData
	graphData *service.FamilyTreeData
	subject   string
	template  string
	dragging  string
	dragPos   fyne.Position
	offsets   map[string]fyne.Position
	seq       uint64
	boot      <-chan struct{}
	ready     <-chan struct{}

	// previewShown is a test seam for the preview dialog; nil opens it.
	previewShown  func(*image.RGBA)
	previewDialog *dialog.CustomDialog
}

func familyTreeTab(w fyne.Window, cat *i18n.Catalog, dbPath string) *FamilyTreeView {
	v := &FamilyTreeView{w: w, cat: cat, dbPath: dbPath, offsets: map[string]fyne.Position{}}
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
	v.Search = widget.NewEntry()
	v.Search.SetPlaceHolder(cat.T("tree.search"))
	v.Search.OnChanged = func(query string) { v.search(query) }
	v.Header = widget.NewLabel("")
	v.Selected = widget.NewLabel("")
	v.Message = widget.NewLabel("")
	v.Message.Wrapping = fyne.TextWrapWord

	v.Rows = container.NewVBox()

	v.Tree = widget.NewTree(v.childUIDs, v.isBranch, v.createNode, v.updateNode)
	v.Tree.OnSelected = func(uid widget.TreeNodeID) {
		if text := v.nodeText(uid); text != "" {
			v.Selected.SetText(v.cat.Tf("tree.selected", text))
		}
	}
	v.Graph = newTreeGraph(v)
	v.Load = newTipButtonWithIcon(cat.T("tree.load"), cat.T("tip.tree.load"), theme.VisibilityIcon(), func() { v.loadPreview() })

	title := widget.NewLabelWithStyle(cat.T("tree.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	controls := widget.NewForm(
		widget.NewFormItem(cat.T("tree.direction"), v.Direction),
		widget.NewFormItem(cat.T("tree.generations"), v.Generations),
	)
	hint := widget.NewLabel(cat.T("tree.drop"))
	hint.Wrapping = fyne.TextWrapWord
	info := container.NewVBox(v.Header, v.Selected, v.Message)
	top := container.NewVBox(
		title,
		controls,
		v.Load,
		hint,
		info,
		widget.NewSeparator(),
	)

	sideTitle := widget.NewLabelWithStyle(cat.T("tree.list"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	side := container.NewBorder(container.NewVBox(sideTitle, v.Search), nil, nil, nil,
		container.NewVScroll(v.Rows))
	moveHint := widget.NewLabelWithStyle(cat.T("tree.move.hint"), fyne.TextAlignCenter, fyne.TextStyle{Italic: true})
	moveHint.Wrapping = fyne.TextWrapWord
	graphBox := container.NewBorder(container.NewPadded(moveHint), nil, nil, nil, container.NewScroll(v.Graph))
	right := container.NewVSplit(graphBox, v.Tree)
	right.SetOffset(0.65)
	body := container.NewHSplit(side, right)
	body.SetOffset(0.24)

	v.Content = container.NewPadded(container.NewBorder(top, nil, nil, nil, body))
	v.boot = v.refreshSubjects()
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

// refreshSubjects reads the bird list and the last stored selection, fills the
// left list and starts loading the pre-filled tree. It closes the channel once
// the list shows the stored rows.
func (v *FamilyTreeView) refreshSubjects() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		rows, err := service.Pigeons(v.dbPath, "")
		prefs, prefErr := service.LoadTreePrefs(v.dbPath)
		if err == nil {
			fyne.DoAndWait(func() {
				v.applySubjects(rows)
				if prefErr != nil {
					prefs = service.TreePrefs{}
				}
				v.applyPrefs(prefs)
			})
			// applyPrefs starts the pre-filled tree load; wait so callers see
			// the list and the tree in a settled state.
			if loading := v.ready; loading != nil {
				<-loading
			}
		}
		close(done)
	}()
	return done
}

// search narrows the left list without touching the displayed tree. The
// newest query wins even when an earlier database read finishes later.
func (v *FamilyTreeView) search(query string) <-chan struct{} {
	done := make(chan struct{})
	seq := atomic.AddUint64(&v.seq, 1)
	go func() {
		rows, err := service.Pigeons(v.dbPath, query)
		fyne.DoAndWait(func() {
			if err == nil && seq == atomic.LoadUint64(&v.seq) {
				v.applySubjects(rows)
			}
		})
		close(done)
	}()
	return done
}

func (v *FamilyTreeView) applySubjects(rows []store.Pigeon) {
	v.subjects = rows
	v.labels = make([]string, 0, len(rows))
	longest := 0
	for _, bird := range rows {
		label := service.PigeonLabel(bird)
		v.labels = append(v.labels, label)
		// The tree measures its node template, not the live label, so a
		// placeholder as long as the widest stored label keeps full rings in
		// view instead of clipping them to the template's empty size.
		if w := len([]rune(label)); w > longest {
			longest = w
		}
	}
	if longest < 12 {
		longest = 12
	}
	v.template = strings.Repeat("W", longest)
	v.Rows.Objects = nil
	for i := range rows {
		row := &treeRow{
			Label: widget.NewLabel(v.labels[i]), view: v, ring: rows[i].Ring,
		}
		v.Rows.Add(row)
	}
	v.Rows.Refresh()
}

func (v *FamilyTreeView) applyPrefs(prefs service.TreePrefs) {
	switch prefs.Direction {
	case service.TreeDescending:
		v.Direction.SetSelectedIndex(1)
	default:
		v.Direction.SetSelectedIndex(0)
	}
	for i, n := range treeGenerations {
		if n == prefs.Generations {
			v.Generations.SetSelectedIndex(i)
		}
	}
	ring := prefs.Ring
	if v.indexOf(ring) < 0 && len(v.subjects) > 0 {
		ring = v.subjects[0].Ring
	}
	v.subject = ring
	v.load()
}

func (v *FamilyTreeView) indexOf(ring string) int {
	for i := range v.subjects {
		if v.subjects[i].Ring == ring {
			return i
		}
	}
	return -1
}

// selected reacts to a list click. The tree is derived from the stored parent
// links, so selecting a bird is enough to fill it.

// selectRing is used by the pigeon context menu: it selects the bird in the
// left list and loads its tree.
func (v *FamilyTreeView) selectRing(ring string) <-chan struct{} {
	v.subject = ring
	if v.indexOf(ring) < 0 {
		// The bird may be hidden by the current filter; the tree can still
		// show it while the list goes back to the full catalogue.
		v.Search.SetText("")
	}
	return v.load()
}

// dropRing is the result of dragging one list row onto the tree area.
func (v *FamilyTreeView) dropRing(ring string) <-chan struct{} {
	return v.selectRing(ring)
}

// drag remembers the ring under the pointer while the primary button is held.
func (v *FamilyTreeView) drag(ring string, pos fyne.Position) {
	v.dragging = ring
	v.dragPos = pos
}

// drop completes a drag. The ring is only accepted when the pointer is still
// over the tree: releasing anywhere else must not change the selection.
func (v *FamilyTreeView) drop() {
	ring, pos := v.dragging, v.dragPos
	v.dragging = ""
	if ring == "" || !v.insideTree(pos) {
		return
	}
	v.dropRing(ring)
}

func (v *FamilyTreeView) insideTree(pos fyne.Position) bool {
	if v.Tree == nil {
		return false
	}
	origin := fyne.CurrentApp().Driver().AbsolutePositionForObject(v.Tree)
	size := v.Tree.Size()
	return pos.X >= origin.X && pos.X <= origin.X+size.Width &&
		pos.Y >= origin.Y && pos.Y <= origin.Y+size.Height
}

// load reads the chosen generation window and replaces the displayed tree.
// The selection is written to the store so the next start is pre-filled. Each
// call waits for the previous one, so a slow earlier read cannot replace a
// newer selection.
func (v *FamilyTreeView) load() <-chan struct{} {
	return v.loadTree(false)
}

// loadPreview is the Carregar button action: it loads the tree and then shows
// the A4 flyer preview for the same bird and generation window.
func (v *FamilyTreeView) loadPreview() <-chan struct{} {
	return v.loadTree(true)
}

func (v *FamilyTreeView) loadTree(withPreview bool) <-chan struct{} {
	previous := v.ready
	done := make(chan struct{})
	v.ready = done
	ring := v.subject
	if ring == "" {
		v.Message.SetText(v.cat.T("tree.select.required"))
		close(done)
		return done
	}
	// reset manual positions when subject changes
	if v.data == nil || v.data.Subject == nil || v.data.Subject.Ring != ring {
		v.offsets = map[string]fyne.Position{}
	}
	direction := v.direction()
	generations := v.generations()
	labels := service.FlyerLabels{
		Title:    v.cat.T("flyer.title"),
		Contacts: v.cat.T("flyer.contacts"),
		Owner:    v.cat.T("pigeons.loft.owner"),
		Loft:     v.cat.T("pigeons.field.loft"),
	}
	go func() {
		if previous != nil {
			<-previous
		}
		data, err := service.FamilyTree(v.dbPath, ring, direction, generations)
		var graph *service.FamilyTreeData
		var photoBytes map[string][]byte
		var preview *image.RGBA
		var previewErr error
		if err == nil {
			graph, _ = service.FamilyTreeGraph(v.dbPath, ring, generations)
			if graph != nil {
				ids := make([]string, 0, len(graph.Nodes))
				for _, n := range graph.Nodes {
					if n.PhotoID != "" {
						ids = append(ids, n.PhotoID)
					}
				}
				photoBytes = service.PhotoBytesByID(v.dbPath, ids)
			}
			_ = service.SaveTreePrefs(v.dbPath, service.TreePrefs{
				Ring: ring, Direction: direction, Generations: generations,
			})
			if withPreview {
				previewGens := generations
				if previewGens > 4 {
					previewGens = 4
				}
				preview, previewErr = flyerPreviewImage(v.dbPath, ring, previewGens, nil, labels)
			}
		}
		fyne.Do(func() {
			if err != nil {
				v.showError(err)
			} else {
				v.data = data
				v.Tree.Refresh()
				v.Tree.OpenAllBranches()
				if graph != nil {
					v.graphData = graph
					v.renderGraph(graph, photoBytes)
				}
				if len(data.Entries) == 0 && (graph == nil || len(graph.Nodes) <= 1) {
					v.Message.SetText(v.cat.T("tree.empty"))
				} else {
					v.Message.SetText(v.cat.Tf("tree.loaded", len(data.Entries)))
				}
				header := v.cat.Tf("tree.coi", data.COI)
				if len(data.Shared) > 0 {
					header += "\n" + v.cat.Tf("tree.common", strings.Join(data.Shared, ", "))
				} else {
					header += "\n" + v.cat.T("tree.no.common")
				}
				v.Header.SetText(header)
				v.Selected.SetText("")
				switch {
				case previewErr != nil:
					v.showError(previewErr)
				case preview != nil:
					v.displayPreview(preview)
				}
			}
			close(done)
		})
	}()
	return done
}

func (v *FamilyTreeView) displayPreview(img *image.RGBA) {
	if v.previewShown != nil {
		v.previewShown(img)
		return
	}
	if v.previewDialog != nil {
		v.previewDialog.Hide()
	}
	v.previewDialog = showFlyerPreview(v.w, v.cat, img)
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

// createNode sizes every tree row to the widest stored label. updateNode then
// replaces the placeholder with the real ring and name.
func (v *FamilyTreeView) createNode(bool) fyne.CanvasObject {
	return widget.NewLabel(v.template)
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

// treeRow is a plain scroll row, so the pointer reaches its tap and drag
// handlers directly instead of being consumed by a list wrapper.
type treeRow struct {
	*widget.Label
	view *FamilyTreeView
	ring string
}

func (r *treeRow) Tapped(*fyne.PointEvent) {
	if r.view != nil {
		r.view.selectRing(r.ring)
	}
}

func (r *treeRow) Dragged(ev *fyne.DragEvent) {
	if r.view != nil {
		r.view.drag(r.ring, ev.AbsolutePosition)
	}
}

func (r *treeRow) DragEnd() {
	if r.view != nil {
		r.view.drop()
	}
}

func (v *FamilyTreeView) moveCard(id string, delta fyne.Delta) {
	if v.Graph != nil {
		v.Graph.moveNode(id, delta)
	}
}

func (v *FamilyTreeView) persistPositions() {
	// session-persisted in v.offsets (updated by graph). Also store to prefs as best-effort.
	if v.subject == "" || v.Graph == nil {
		return
	}
	// keep in memory only; offsets already updated.
}

func (v *FamilyTreeView) renderGraph(data *service.FamilyTreeData, photoBytes map[string][]byte) {
	if v.Graph == nil || data == nil {
		return
	}
	// keep offsets across reloads for same subject? reset when subject changes
	defaults := treeDefaultPositions(data.Nodes)
	photos := map[string]fyne.Resource{}
	for _, n := range data.Nodes {
		if data := photoBytes[n.PhotoID]; len(data) > 0 {
			photos[n.ID] = fyne.NewStaticResource(n.ID+".jpg", data)
		}
	}
	v.Graph.setData(data.Nodes, defaults, photos)
	v.Graph.Refresh()
}
