// SPDX-License-Identifier: MIT

package mcp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"strings"
	"testing"
)

func TestToolCOICalculator(t *testing.T) {
	s := testServer(t, "pt-PT")
	got := resultText(t, callTool(t, s, ToolCOICalculator, map[string]any{
		"male":   map[string]any{"self": "Macho Exemplo", "sire": "Irmão 1", "sire_sire": "Avô Paterno", "sire_dam": "Avó Paterna"},
		"female": map[string]any{"self": "Fêmea Exemplo", "sire": "Irmão 2", "sire_sire": "AVO PATERNO", "sire_dam": "avo paterna"},
	}))
	if !strings.Contains(string(got), `"inbreeding":0.0625`) || !strings.Contains(string(got), `"shared_ancestors":["avo paterna","avo paterno"]`) {
		t.Fatalf("COI result = %s", got)
	}
	if msg := callToolFails(t, s, ToolCOICalculator, map[string]any{"male": map[string]any{"self": "A"}, "female": map[string]any{}}); !strings.Contains(msg, "fêmea") && !strings.Contains(msg, "Preencha") {
		t.Fatalf("missing parent error = %q", msg)
	}
	if msg := callToolFails(t, s, ToolCOICalculator, map[string]any{
		"male": map[string]any{"self": "A"}, "female": map[string]any{"self": " a "},
	}); !strings.Contains(msg, "mesmo pombo") {
		t.Fatalf("same parent error = %q", msg)
	}
}

func TestToolColourCalculator(t *testing.T) {
	s := testServer(t, "en")
	got := resultText(t, callTool(t, s, ToolColorCalculator, map[string]any{
		"male":   map[string]any{"base": "blue", "pattern": "bar"},
		"female": map[string]any{"base": "blue", "pattern": "bar"},
	}))
	if !strings.Contains(string(got), `"probability":0.5`) || !strings.Contains(string(got), `"sex":"male"`) || !strings.Contains(string(got), `"sex":"female"`) {
		t.Fatalf("colour result = %s", got)
	}
	if msg := callToolFails(t, s, ToolColorCalculator, map[string]any{
		"male": map[string]any{"base": "blue", "pattern": "bar"}, "female": map[string]any{"base": "green", "pattern": "bar"},
	}); !strings.Contains(strings.ToLower(msg), "base") {
		t.Fatalf("invalid base error = %q", msg)
	}
}

func TestToolPedigreeImageAndSaleLine(t *testing.T) {
	s := seededServer(t)
	ring := subjectRing(t, s, true)
	var image struct {
		Bytes     int    `json:"bytes"`
		PNGBase64 string `json:"png_base64"`
	}
	if err := json.Unmarshal(resultText(t, callTool(t, s, ToolPedigreeImage, map[string]any{
		"ring": ring, "template": "pedigree-4-mono", "generations": 4,
	})), &image); err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(image.PNGBase64)
	if err != nil || image.Bytes != len(data) || !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("PNG bytes=%d decoded=%d err=%v", image.Bytes, len(data), err)
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width < 1000 || cfg.Height < 1400 {
		t.Fatalf("PNG config = %+v, %v", cfg, err)
	}
	if msg := callToolFails(t, s, ToolPedigreeImage, map[string]any{"ring": ring, "template": "flyer-a4"}); msg == "" {
		t.Fatal("flyer template accepted as pedigree image")
	}

	if got := resultText(t, callTool(t, s, ToolSaleLineGet, nil)); !strings.Contains(string(got), `"line":""`) {
		t.Fatalf("initial sale line = %s", got)
	}
	if got := resultText(t, callTool(t, s, ToolSaleLineSet, map[string]any{"line": "  À venda   50 € "})); !strings.Contains(string(got), `"line":"À venda 50 €"`) {
		t.Fatalf("set sale line = %s", got)
	}
	if got := resultText(t, callTool(t, s, ToolSaleLineGet, nil)); !strings.Contains(string(got), `"line":"À venda 50 €"`) {
		t.Fatalf("sale line read back = %s", got)
	}
}
