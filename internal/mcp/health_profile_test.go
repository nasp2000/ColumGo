// SPDX-License-Identifier: MIT

package mcp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/service"
)

func TestToolHealthRecordsAndCertificate(t *testing.T) {
	s := seededServer(t)
	ring := subjectRing(t, s, false)
	added := resultText(t, callTool(t, s, ToolHealthAdd, map[string]any{
		"ring": ring, "kind": "vacina", "date": "2026-04-10", "product": "PMV-1", "dose": "0.2", "unit": "ml",
		"vet": "Dra. Ana", "booster_date": "2027-04-10", "notes": "anual",
	}))
	var rec struct{ ID, Ring, Kind, Date string }
	if err := json.Unmarshal(added, &rec); err != nil || rec.ID == "" || rec.Ring != ring || rec.Kind != "vacina" || rec.Date != "2026-04-10" {
		t.Fatalf("added health = %s (%v)", added, err)
	}
	listed := resultText(t, callTool(t, s, ToolHealthList, map[string]any{"ring": ring}))
	if !strings.Contains(string(listed), `"product":"PMV-1"`) || !strings.Contains(string(listed), `"booster_date":"2027-04-10"`) {
		t.Fatalf("health list = %s", listed)
	}
	for _, bad := range []map[string]any{
		{"ring": ring, "kind": "", "date": "2026-04-10"},
		{"ring": ring, "kind": "vacina", "date": "10-04-2026"},
	} {
		if callToolFails(t, s, ToolHealthAdd, bad) == "" {
			t.Fatalf("invalid health accepted: %v", bad)
		}
	}
	var cert struct {
		Bytes     int
		PDFBase64 string `json:"pdf_base64"`
	}
	if err := json.Unmarshal(resultText(t, callTool(t, s, ToolHealthCertificate, nil)), &cert); err != nil {
		t.Fatal(err)
	}
	pdf, _ := base64.StdEncoding.DecodeString(cert.PDFBase64)
	if cert.Bytes != len(pdf) || !bytes.HasPrefix(pdf, []byte("%PDF-")) || len(pdf) < 10000 {
		t.Fatalf("certificate = %d bytes", cert.Bytes)
	}
	if got := resultText(t, callTool(t, s, ToolHealthDelete, map[string]any{"id": rec.ID})); !strings.Contains(string(got), `"deleted":true`) {
		t.Fatalf("delete = %s", got)
	}
	if callToolFails(t, s, ToolHealthDelete, map[string]any{"id": rec.ID}) == "" {
		t.Fatal("missing health delete accepted")
	}
}

func TestToolLoftProfileLogoAndNestCard(t *testing.T) {
	s := seededServer(t)
	if got := resultText(t, callTool(t, s, ToolProfileSet, map[string]any{"name": "Pombal do Demo", "contacts": "Rua A · 910 000 000"})); !strings.Contains(string(got), `"name":"Pombal do Demo"`) {
		t.Fatalf("profile set = %s", got)
	}
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	img.Set(1, 1, color.RGBA{R: 30, G: 90, B: 140, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())
	if got := resultText(t, callTool(t, s, ToolLogoImport, map[string]any{"name": "logo.png", "data_base64": encoded})); !strings.Contains(string(got), `"has_logo":true`) {
		t.Fatalf("logo import = %s", got)
	}
	if callToolFails(t, s, ToolLogoImport, map[string]any{"data_base64": base64.StdEncoding.EncodeToString([]byte("not image"))}) == "" {
		t.Fatal("invalid logo accepted")
	}
	if got := resultText(t, callTool(t, s, ToolProfileGet, nil)); !strings.Contains(string(got), `"contacts":"Rua A · 910 000 000"`) || !strings.Contains(string(got), `"has_logo":true`) {
		t.Fatalf("profile get = %s", got)
	}
	birds, err := service.Pigeons(s.dbPath, "")
	if err != nil || len(birds) < 2 {
		t.Fatalf("pigeons = %d, %v", len(birds), err)
	}
	pair, err := service.PlanBreedingPair(s.dbPath, "2026", birds[0].ID, birds[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ActivateBreedingPair(s.dbPath, pair.ID, "Ninho 1", "2026-03-01"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RecordClutch(s.dbPath, pair.ID, 2, "2026-03-05", ""); err != nil {
		t.Fatal(err)
	}
	var card struct {
		Bytes     int
		PDFBase64 string `json:"pdf_base64"`
	}
	if err := json.Unmarshal(resultText(t, callTool(t, s, ToolNestCard, map[string]any{"pair_id": pair.ID})), &card); err != nil {
		t.Fatal(err)
	}
	pdf, _ := base64.StdEncoding.DecodeString(card.PDFBase64)
	if card.Bytes != len(pdf) || !bytes.HasPrefix(pdf, []byte("%PDF-")) || len(pdf) < 10000 {
		t.Fatalf("nest card = %d bytes", card.Bytes)
	}
	if callToolFails(t, s, ToolNestCard, map[string]any{"pair_id": "missing"}) == "" {
		t.Fatal("missing pair accepted")
	}
}
