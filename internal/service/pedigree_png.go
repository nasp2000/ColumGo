// SPDX-License-Identifier: MIT

package service

import (
	"bytes"
	"fmt"
	"image/png"
	"strconv"
	"strings"

	"github.com/nasp2000/columgo/assets"
	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/store"
)

// PedigreePNG renders the same A4 pedigree layout used for PDF and printing
// as a PNG image, without recording a document. Template and generations
// follow the document templates (for example pedigree-4-mono).
func PedigreePNG(dbPath, ring, template, title string, generations int, labels PedigreeLabels) ([]byte, error) {
	if strings.TrimSpace(template) == "" {
		template = "pedigree-4"
	}
	raw, err := assets.Template(template + ".json")
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrPedigreeTemplate, template)
	}
	tpl, err := doc.ParseTemplate(raw)
	if err != nil {
		return nil, err
	}
	if tpl.Kind != doc.KindPedigree {
		return nil, fmt.Errorf("%w: %s", ErrPedigreeTemplate, template)
	}
	if generations == 0 {
		generations = tpl.Generations
	}
	if generations < 3 || generations > 6 {
		return nil, &store.Error{Key: store.KeyGenerationsInvalid, Value: strconv.Itoa(generations)}
	}
	input, err := PedigreeDataWithLabels(dbPath, ring, title, generations, labels)
	if err != nil {
		return nil, err
	}
	input.Style = tpl.Style
	input.Style.Generations = generations
	img, err := doc.RenderImage(doc.Pedigree(*input), 6)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
