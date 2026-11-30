// SPDX-License-Identifier: MIT

package doc

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// The golden file is the layout model itself, not a rendered bitmap: it is
// platform-independent and catches any change in coordinates, colours, fonts
// or visible text. Run with COLUMGO_UPDATE_GOLDEN=1 to regenerate it.
const goldenIRPath = "testdata/pedigree-ir.json"

var (
	pdfTextOperator = regexp.MustCompile(`/(F[0-9]+)\s+[0-9.]+\s+Tf|<([0-9A-Fa-f]+)>\s*Tj|\[\s*((?:<[0-9A-Fa-f]+>\s*)+)\]\s*TJ`)
	pdfHexString    = regexp.MustCompile(`<([0-9A-Fa-f]+)>`)
	cmapRangeLine   = regexp.MustCompile(`^<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>$`)
	cmapCharLine    = regexp.MustCompile(`^<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>$`)
)

// demoPedigreeInput is the fixture shared by the renderer test and the golden
// test. The timestamp is fixed so the footer does not depend on the clock.
func demoPedigreeInput() PedigreeInput {
	return PedigreeInput{
		Title:        "Pedigree",
		Loft:         "Pombal Demo",
		Contacts:     []string{"Pombal Demo", "demo@example.pt"},
		Tree:         demoTree(),
		Style:        DefaultStyle(),
		Generated:    demoGenerated(),
		COI:          0.0625,
		Completeness: 0.5,
	}
}

// goldenIR converts the layout model into a stable JSON document. Embedded
// fonts, alignments and vertical alignments are written by name so that an
// accidental renumbering is visible in the golden file.
func goldenIR(d *Document) ([]byte, error) {
	return goldenIRWith(d, goldenElement)
}

// goldenIRWith is the same stable encoding with a caller-supplied element
// encoder. The pedigree golden rejects images; the flyer golden records only
// their stable geometry and pixel size, never pixels.
func goldenIRWith(d *Document, encode func(Element) (map[string]any, error)) ([]byte, error) {
	if d == nil {
		return nil, errors.New("doc: nil document has no IR")
	}
	page := struct {
		WidthMM  float64 `json:"width_mm"`
		HeightMM float64 `json:"height_mm"`
	}{WidthMM: d.Page.WidthMM, HeightMM: d.Page.HeightMM}
	elements := make([]map[string]any, 0, len(d.Elements))
	for _, el := range d.Elements {
		item, err := encode(el)
		if err != nil {
			return nil, err
		}
		elements = append(elements, item)
	}
	return json.MarshalIndent(struct {
		Page     any              `json:"page"`
		Elements []map[string]any `json:"elements"`
	}{Page: page, Elements: elements}, "", "  ")
}

func goldenElement(el Element) (map[string]any, error) {
	switch e := el.(type) {
	case Rect:
		item := map[string]any{
			"kind": "rect", "x": e.X, "y": e.Y, "w": e.W, "h": e.H,
		}
		if e.Fill != nil {
			item["fill"] = hexColor(*e.Fill)
		}
		if e.Stroke != nil {
			item["stroke"] = hexColor(*e.Stroke)
			item["stroke_width"] = e.StrokeWidth
		}
		return item, nil
	case Text:
		lines := make([]map[string]any, 0, len(e.Lines))
		for _, ln := range e.Lines {
			lines = append(lines, map[string]any{
				"text": ln.Text, "font": fontLabel(ln.Font), "size": ln.Size,
				"color": hexColor(ln.Color), "space": ln.Space, "wrap": ln.Wrap,
			})
		}
		return map[string]any{
			"kind": "text", "x": e.X, "y": e.Y, "w": e.W, "h": e.H,
			"align": alignLabel(e.Align), "valign": vAlignLabel(e.VAlign),
			"padding": e.Padding, "lines": lines,
		}, nil
	case Line:
		return map[string]any{
			"kind": "line", "x1": e.X1, "y1": e.Y1, "x2": e.X2, "y2": e.Y2,
			"width": e.Width, "color": hexColor(e.Color),
		}, nil
	default:
		return nil, fmt.Errorf("doc: golden IR cannot encode %T", el)
	}
}

func hexColor(c Color) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

func fontLabel(f Font) string {
	switch f {
	case SansBold:
		return "sans-bold"
	case Serif:
		return "serif"
	case Sans:
		return "sans"
	default:
		return fmt.Sprintf("font-%d", int(f))
	}
}

func alignLabel(a Align) string {
	switch a {
	case AlignCenter:
		return "center"
	case AlignRight:
		return "right"
	case AlignLeft:
		return "left"
	default:
		return fmt.Sprintf("align-%d", int(a))
	}
}

func vAlignLabel(v VAlign) string {
	switch v {
	case VAlignMiddle:
		return "middle"
	case VAlignBottom:
		return "bottom"
	case VAlignTop:
		return "top"
	default:
		return fmt.Sprintf("valign-%d", int(v))
	}
}

// Typical case: the fixture produces a stable A4 layout whose PDF, read back
// by an independent parser, is one A4 page and contains the subject's ring
// and name. The golden file is the canonical JSON of that layout.
func TestPedigreeIRGolden(t *testing.T) {
	in := demoPedigreeInput()
	d := Pedigree(in)
	if len(d.Elements) == 0 {
		t.Fatal("pedigree produced no elements")
	}
	got, err := goldenIR(d)
	if err != nil {
		t.Fatal(err)
	}

	pdf, err := RenderPDF(d)
	if err != nil {
		t.Fatalf("RenderPDF: %v", err)
	}
	text := pdfPageText(t, pdf)
	for _, want := range []string{"POR 24 1234567", "Alcance"} {
		if !strings.Contains(text, want) {
			t.Errorf("PDF text is missing %q; decoded text: %q", want, text)
		}
	}

	if os.Getenv("COLUMGO_UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll(filepath.Dir(goldenIRPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenIRPath, append(got, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(goldenIRPath)
	if errors.Is(err, os.ErrNotExist) {
		// The golden is generated on the first CI run and committed from the
		// test log without needing a local build on the target machine. Failing
		// here makes go test print the buffered chunks even without -v.
		encoded := base64.StdEncoding.EncodeToString(got)
		const chunk = 4096
		for i := 0; i < len(encoded); i += chunk {
			end := i + chunk
			if end > len(encoded) {
				end = len(encoded)
			}
			t.Logf("GOLDEN_IR_BASE64 %d %s", i/chunk, encoded[i:end])
		}
		t.Fatalf("golden file %s is missing; commit it from the GOLDEN_IR_BASE64 log", goldenIRPath)
	}
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bytes.TrimSuffix(want, []byte("\n"))) {
		t.Fatalf("pedigree IR changed:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

// Boundary case: the smallest supported generation count produces a shorter
// document that still renders as one A4 page with the subject printed.
func TestPedigreeIRGenerationLimit(t *testing.T) {
	in := demoPedigreeInput()
	in.Style.Generations = 3
	d := Pedigree(in)
	if len(d.Elements) == 0 || len(d.Elements) >= len(Pedigree(demoPedigreeInput()).Elements) {
		t.Fatalf("three-generation element count = %d, expected fewer than four generations", len(d.Elements))
	}
	got, err := goldenIR(d)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(got, []byte(`"text": "POR 24 1234567"`)) {
		t.Fatal("truncated pedigree lost the subject ring")
	}
	if bytes.Contains(got, []byte("—")) {
		t.Fatal("three generations have no empty fourth-generation slots")
	}
	pdf, err := RenderPDF(d)
	if err != nil {
		t.Fatal(err)
	}
	text := pdfPageText(t, pdf)
	for _, want := range []string{"POR 24 1234567", "Alcance"} {
		if !strings.Contains(text, want) {
			t.Errorf("PDF text is missing %q: %q", want, text)
		}
	}
}

// Degenerate case: without a tree the subject block and all connectors are
// absent, but the sheet, header, rules and footer still make a valid PDF.
func TestPedigreeIRWithoutTree(t *testing.T) {
	in := demoPedigreeInput()
	in.Tree = nil
	d := Pedigree(in)
	got, err := goldenIR(d)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(got, []byte(`"kind": "line"`)) || bytes.Contains(got, []byte("Alcance")) {
		t.Fatal("empty tree should not print connectors or the subject")
	}
	pdf, err := RenderPDF(d)
	if err != nil {
		t.Fatal(err)
	}
	text := pdfPageText(t, pdf)
	if !strings.Contains(text, "Pedigree") || strings.Contains(text, "Alcance") {
		t.Fatalf("empty-tree PDF text = %q", text)
	}
}

// Invalid case: a photo cannot be represented as stable JSON, so the golden
// encoder must reject it instead of silently producing a different shape.
func TestPedigreeIRRejectsImages(t *testing.T) {
	d := &Document{Page: A4}
	d.Add(Image{X: 1, Y: 1, W: 10, H: 10, Img: imageGray()})
	if _, err := goldenIR(d); err == nil {
		t.Fatal("golden IR should reject image elements")
	}
}

// pdfPageText checks the page geometry with pdfcpu and decodes the visible
// text from the ToUnicode maps of the embedded font subsets.
func pdfPageText(t *testing.T, pdf []byte) string {
	t.Helper()
	ctx, err := pdfcpu.Read(bytes.NewReader(pdf), nil)
	if err != nil {
		t.Fatalf("pdfcpu cannot read the PDF: %v", err)
	}
	if err := ctx.EnsurePageCount(); err != nil {
		t.Fatalf("page count: %v", err)
	}
	if ctx.PageCount != 1 {
		t.Fatalf("pages = %d, want 1", ctx.PageCount)
	}
	dims, err := ctx.PageDims()
	if err != nil {
		t.Fatalf("page dimensions: %v", err)
	}
	if len(dims) != 1 || dims[0].Width != 595 || dims[0].Height != 842 {
		t.Fatalf("page dimensions = %v, want one 595x842 pt page", dims)
	}

	page, _, _, err := ctx.PageDict(1, false)
	if err != nil {
		t.Fatalf("page dictionary: %v", err)
	}
	resources, err := pdfDict(ctx, page, "Resources")
	if err != nil {
		t.Fatal(err)
	}
	fonts, err := pdfDict(ctx, resources, "Font")
	if err != nil {
		t.Fatal(err)
	}
	cmaps := map[string]map[uint16]string{}
	for name, obj := range fonts {
		fd, err := pdfDictObject(ctx, obj)
		if err != nil {
			continue
		}
		tu := fd.IndirectRefEntry("ToUnicode")
		if tu == nil {
			continue
		}
		sd, _, err := ctx.DereferenceStreamDict(*tu)
		if err != nil || sd == nil {
			continue
		}
		if err := sd.Decode(); err != nil {
			continue
		}
		cmaps[strings.TrimPrefix(name, "/")] = parseToUnicode(sd.Content)
	}

	content, err := pdfcpu.ExtractPageContent(ctx, 1)
	if err != nil {
		t.Fatalf("page content: %v", err)
	}
	raw, err := io.ReadAll(content)
	if err != nil {
		t.Fatalf("page content: %v", err)
	}
	current := ""
	var out strings.Builder
	for _, groups := range pdfTextOperator.FindAllStringSubmatch(string(raw), -1) {
		switch {
		case groups[1] != "":
			current = groups[1]
		case groups[2] != "":
			out.WriteString(decodeGlyphs(groups[2], cmaps[current]))
		case groups[3] != "":
			for _, hexGroup := range pdfHexString.FindAllStringSubmatch(groups[3], -1) {
				out.WriteString(decodeGlyphs(hexGroup[1], cmaps[current]))
			}
		}
	}
	return out.String()
}

func pdfDict(ctx *model.Context, d types.Dict, key string) (types.Dict, error) {
	obj, found := d.Find(key)
	if !found {
		return nil, fmt.Errorf("doc: PDF page has no %s", key)
	}
	return pdfDictObject(ctx, obj)
}

func pdfDictObject(ctx *model.Context, obj types.Object) (types.Dict, error) {
	switch v := obj.(type) {
	case types.Dict:
		return v, nil
	case types.IndirectRef:
		resolved, err := ctx.FindObject(int(v.ObjectNumber.Value()))
		if err != nil {
			return nil, err
		}
		d, ok := resolved.(types.Dict)
		if !ok {
			return nil, fmt.Errorf("doc: expected a dictionary, got %T", resolved)
		}
		return d, nil
	default:
		return nil, fmt.Errorf("doc: expected a dictionary, got %T", obj)
	}
}

// parseToUnicode reads the one-entry bfrange and bfchar records written for
// gopdf's embedded subsets; the array form is deliberately not needed.
func parseToUnicode(raw []byte) map[uint16]string {
	m := map[uint16]string{}
	mode := ""
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasSuffix(line, "beginbfchar") {
			mode = "char"
			continue
		}
		if strings.HasSuffix(line, "beginbfrange") {
			mode = "range"
			continue
		}
		if strings.HasPrefix(line, "endbfchar") || strings.HasPrefix(line, "endbfrange") {
			mode = ""
			continue
		}
		if mode == "char" {
			if g := cmapCharLine.FindStringSubmatch(line); g != nil {
				if code, ok := parseHexCode(g[1]); ok {
					m[code] = decodeUTF16BE(g[2])
				}
			}
			continue
		}
		if mode != "range" {
			continue
		}
		g := cmapRangeLine.FindStringSubmatch(line)
		if g == nil {
			continue
		}
		lo, okLo := parseHexCode(g[1])
		hi, okHi := parseHexCode(g[2])
		if !okLo || !okHi {
			continue
		}
		units := utf16Units(g[3])
		for i := int(lo); i <= int(hi) && i-int(lo) < len(units); i++ {
			m[uint16(i)] = string(utf16.Decode([]uint16{units[i-int(lo)]}))
		}
		if lo == hi {
			m[lo] = decodeUTF16BE(g[3])
		}
	}
	return m
}

func parseHexCode(s string) (uint16, bool) {
	v, err := strconv.ParseUint(s, 16, 16)
	if err != nil {
		return 0, false
	}
	return uint16(v), true
}

func utf16Units(s string) []uint16 {
	data, err := hex.DecodeString(s)
	if err != nil || len(data)%2 != 0 {
		return nil
	}
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
	}
	return units
}

func decodeUTF16BE(s string) string {
	return string(utf16.Decode(utf16Units(s)))
}

func decodeGlyphs(s string, cmap map[uint16]string) string {
	data, err := hex.DecodeString(s)
	if err != nil {
		return ""
	}
	var out strings.Builder
	for i := 0; i+1 < len(data); i += 2 {
		code := uint16(data[i])<<8 | uint16(data[i+1])
		out.WriteString(cmap[code])
	}
	return out.String()
}

// imageGray keeps the invalid-case fixture dependency-free.
func imageGray() *image.Gray {
	return image.NewGray(image.Rect(0, 0, 1, 1))
}
