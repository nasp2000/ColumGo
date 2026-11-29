// SPDX-License-Identifier: MIT

package assets

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image/png"
	"io/fs"
	"testing"
)

var iconSizes = []int{16, 32, 48, 64, 128, 256, 512}

func decodePNG(t *testing.T, data []byte) (int, int) {
	t.Helper()
	image, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decoding PNG icon: %v", err)
	}
	bounds := image.Bounds()
	return bounds.Dx(), bounds.Dy()
}

// Typical case: the icon handed to Fyne is a real 256x256 PNG.
func TestEmbeddedIcon(t *testing.T) {
	raw, err := Icon()
	if err != nil {
		t.Fatal(err)
	}
	width, height := decodePNG(t, raw)
	if width != 256 || height != 256 {
		t.Fatalf("Icon() = %dx%d, want 256x256", width, height)
	}
}

// Boundary case: every committed raster size decodes at the size it declares,
// and the scalable source is well-formed XML.
func TestEmbeddedIconSizes(t *testing.T) {
	for _, size := range iconSizes {
		name := fmt.Sprintf("icons/icon-%d.png", size)
		raw, err := fs.ReadFile(FS, name)
		if err != nil {
			t.Fatal(err)
		}
		width, height := decodePNG(t, raw)
		if width != size || height != size {
			t.Errorf("%s = %dx%d, want %dx%d", name, width, height, size, size)
		}
	}

	raw, err := fs.ReadFile(FS, "icons/icon.svg")
	if err != nil {
		t.Fatal(err)
	}
	var svg struct {
		XMLName xml.Name `xml:"svg"`
		Width   string   `xml:"width,attr"`
		Height  string   `xml:"height,attr"`
	}
	if err := xml.Unmarshal(raw, &svg); err != nil {
		t.Fatalf("icon.svg is not valid XML: %v", err)
	}
	if svg.XMLName.Local != "svg" || svg.Width != "1024" || svg.Height != "1024" {
		t.Fatalf("icon.svg = %s %sx%s, want svg 1024x1024", svg.XMLName.Local, svg.Width, svg.Height)
	}
}

// Invalid case: a missing icon name and truncated image data are rejected
// instead of quietly reaching the window or the desktop entry.
func TestEmbeddedIconRejectsMissingOrBrokenData(t *testing.T) {
	if _, err := fs.ReadFile(FS, "icons/icon-999.png"); err == nil {
		t.Error("missing icon was accepted")
	}
	raw, err := Icon()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(raw[:len(raw)/2])); err == nil {
		t.Error("truncated icon was accepted")
	}
}
