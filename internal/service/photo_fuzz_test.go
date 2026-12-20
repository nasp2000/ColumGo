// SPDX-License-Identifier: MIT

package service

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// FuzzPreparePhoto checks arbitrary bytes and tiny header-shaped inputs cannot
// panic or produce an unbounded stored JPEG.
func FuzzPreparePhoto(f *testing.F) {
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 200, A: 255})
	_ = png.Encode(&buf, img)
	f.Add(buf.Bytes())
	f.Add([]byte("not an image"))
	f.Add(hugePNGHeader(50000, 50000))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 64<<20 {
			return
		}
		out, point, _, err := preparePhoto("foto.png", data)
		if err != nil {
			return
		}
		if len(out) == 0 || len(out) > 1<<20 || point.X <= 0 || point.Y <= 0 {
			t.Fatalf("unexpected stored photo: %d bytes, %v", len(out), point)
		}
	})
}
