// SPDX-License-Identifier: MIT

package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/service"
)

// treeCard is a draggable node showing one pigeon (photo + ring + name).
type treeCard struct {
	widget.BaseWidget
	view    *FamilyTreeView
	node    service.TreeNode
	box     *fyne.Container
	ringLbl *widget.Label
	nameLbl *widget.Label
}

func newTreeCard(v *FamilyTreeView, node service.TreeNode, photo fyne.Resource) *treeCard {
	c := &treeCard{view: v, node: node}
	c.ExtendBaseWidget(c)

	bg := canvas.NewRectangle(color.NRGBA{R: 250, G: 250, B: 245, A: 255})
	bg.StrokeColor = color.NRGBA{R: 120, G: 120, B: 120, A: 255}
	bg.StrokeWidth = 1
	switch node.Sex {
	case "M":
		bg.StrokeColor = color.NRGBA{R: 40, G: 90, B: 160, A: 255}
	case "F":
		bg.StrokeColor = color.NRGBA{R: 160, G: 70, B: 110, A: 255}
	}
	if node.Role == "subject" {
		bg.StrokeWidth = 2
		bg.FillColor = color.NRGBA{R: 255, G: 252, B: 235, A: 255}
	}

	var img fyne.CanvasObject
	if photo != nil {
		im := canvas.NewImageFromResource(photo)
		im.FillMode = canvas.ImageFillContain
		im.SetMinSize(fyne.NewSize(48, 48))
		img = im
	} else {
		ph := canvas.NewRectangle(color.NRGBA{R: 225, G: 225, B: 225, A: 255})
		ph.SetMinSize(fyne.NewSize(48, 48))
		img = ph
	}
	name := node.Name
	if name == "" {
		name = "—"
	}
	ringLbl := widget.NewLabel(node.Ring)
	ringLbl.TextStyle = fyne.TextStyle{Bold: true}
	ringLbl.Truncation = fyne.TextTruncateEllipsis
	nameLbl := widget.NewLabel(name)
	nameLbl.Truncation = fyne.TextTruncateEllipsis
	c.ringLbl, c.nameLbl = ringLbl, nameLbl
	text := container.NewVBox(ringLbl, nameLbl)
	c.box = container.NewMax(bg, container.NewPadded(container.NewBorder(nil, nil, container.NewVBox(img), nil, text)))
	return c
}

func (c *treeCard) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(c.box)
}

func (c *treeCard) Dragged(ev *fyne.DragEvent) {
	if c.view != nil {
		c.view.moveCard(c.node.ID, ev.Dragged)
	}
}

func (c *treeCard) DragEnd() {
	if c.view != nil {
		c.view.persistPositions()
	}
}

func (c *treeCard) Tapped(*fyne.PointEvent) {
	if c.view != nil {
		c.view.Selected.SetText(c.view.cat.Tf("tree.selected", c.node.Ring+" — "+c.node.Name))
	}
}
