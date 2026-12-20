// SPDX-License-Identifier: MIT

package main

import (
	"image"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"

	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
)

// flyerPreviewScale is two pixels per millimetre: enough to read the A4 sheet
// on screen while keeping the RGBA page under a megabyte.
const flyerPreviewScale = 2.0

// flyerPreviewImage renders the same A4 layout model used for the PDF without
// parsing the PDF back, so the preview cannot drift from the printed sheet.
func flyerPreviewImage(dbPath, ring string, generations int, contactLines []string, labels service.FlyerLabels) (*image.RGBA, error) {
	input, err := service.FlyerDataWithOptions(dbPath, ring, "flyer-a4", labels, generations, contactLines)
	if err != nil {
		return nil, err
	}
	return doc.RenderImage(doc.Flyer(*input), flyerPreviewScale)
}

// showFlyerPreview displays a rendered sheet in a closable dialog.
func showFlyerPreview(w fyne.Window, cat *i18n.Catalog, img image.Image) *dialog.CustomDialog {
	picture := canvas.NewImageFromImage(img)
	picture.FillMode = canvas.ImageFillContain
	picture.SetMinSize(fyne.NewSize(420, 594))
	d := dialog.NewCustom(cat.T("flyer.preview.title"), cat.T("common.close"),
		container.NewScroll(picture), w)
	d.Resize(fyne.NewSize(520, 680))
	d.Show()
	return d
}
