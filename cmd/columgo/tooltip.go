// SPDX-License-Identifier: MIT

package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// tipButton is a button that explains itself while hovered. Fyne has no
// native tooltip widget, so the hint is a small popup under the button.
type tipButton struct {
	*widget.Button
	tip   string
	popup *widget.PopUp
}

func newTipButton(text, tip string, tapped func()) *tipButton {
	return &tipButton{Button: widget.NewButton(text, tapped), tip: tip}
}

func newTipButtonWithIcon(text, tip string, icon fyne.Resource, tapped func()) *tipButton {
	return &tipButton{Button: widget.NewButtonWithIcon(text, icon, tapped), tip: tip}
}

func (b *tipButton) MouseIn(ev *desktop.MouseEvent) {
	b.Button.MouseIn(ev)
	if b.tip == "" || b.popup != nil {
		return
	}
	canvas := fyne.CurrentApp().Driver().CanvasForObject(b)
	if canvas == nil {
		return
	}
	hint := widget.NewLabel(b.tip)
	hint.TextStyle = fyne.TextStyle{Italic: true}
	b.popup = widget.NewPopUp(hint, canvas)
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(b)
	b.popup.ShowAtPosition(pos.Add(fyne.NewPos(0, b.Size().Height+4)))
}

func (b *tipButton) MouseOut() {
	b.Button.MouseOut()
	if b.popup != nil {
		b.popup.Hide()
		b.popup = nil
	}
}
