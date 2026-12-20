// SPDX-License-Identifier: MIT

package mcp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

func seededServer(t *testing.T) *Server {
	t.Helper()
	s := testServer(t, "pt-PT")
	loft, err := service.AddLoft(s.dbPath, store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddContact(s.dbPath, store.ContactInput{Name: "Base", Entity: "loft", EntityID: loft.ID}); err != nil {
		t.Fatal(err)
	}
	sire, err := service.AddPigeon(s.dbPath, store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 1000001", Name: "Pai", Sex: "M"})
	if err != nil {
		t.Fatal(err)
	}
	dam, err := service.AddPigeon(s.dbPath, store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 1000002", Name: "Mae", Sex: "F"})
	if err != nil {
		t.Fatal(err)
	}
	for i, ring := range []string{"POR 24 1000003", "POR 24 1000004"} {
		p, err := service.AddPigeon(s.dbPath, store.PigeonInput{LoftID: loft.ID, Ring: ring, Name: "Filho", Sex: "?"})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if err := service.SetPigeonParents(s.dbPath, p.Ring, sire.Ring, dam.Ring); err != nil {
				t.Fatal(err)
			}
		}
	}
	return s
}

func subjectRing(t *testing.T, s *Server, withParents bool) string {
	t.Helper()
	birds, err := service.Pigeons(s.dbPath, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, bird := range birds {
		if withParents && bird.SireID != "" {
			return bird.Ring
		}
		if !withParents && bird.SireID == "" && bird.DamID == "" {
			return bird.Ring
		}
	}
	t.Fatal("no suitable subject")
	return ""
}

// Typical case: the foundation tools read real counters and birds.
func TestToolFoundation(t *testing.T) {
	s := testServer(t, "pt-PT")
	empty := resultText(t, callTool(t, s, ToolOverview, nil))
	if !strings.Contains(string(empty), `"Pigeons":0`) {
		t.Fatalf("empty overview = %s", empty)
	}
	seeded := seededServer(t)
	overview := resultText(t, callTool(t, seeded, ToolOverview, nil))
	if !strings.Contains(string(overview), `"Pigeons":4`) {
		t.Fatalf("overview = %s", overview)
	}
	ring := subjectRing(t, seeded, false)
	list := resultText(t, callTool(t, seeded, ToolPigeons, map[string]any{"query": ring}))
	if !strings.Contains(string(list), ring) {
		t.Fatalf("pigeons = %s", list)
	}
	lofts := resultText(t, callTool(t, seeded, ToolLofts, nil))
	if !strings.Contains(string(lofts), `"ID"`) {
		t.Fatalf("lofts = %s", lofts)
	}
}

// Typical case: contacts can be added, listed, updated and deleted through the
// service. Limit case: a loft-bound contact uses only its required fields.
// Invalid case: store rejections are translated into tool errors.
func TestToolContacts(t *testing.T) {
	s := seededServer(t)
	added := callTool(t, s, ToolContactsAdd, map[string]any{
		"name": "Ana", "phone": "123", "email": "ana@example.test",
	})
	var contact store.Contact
	if err := json.Unmarshal(resultText(t, added), &contact); err != nil {
		t.Fatal(err)
	}
	if contact.ID == "" || contact.Name != "Ana" || contact.Phone != "123" {
		t.Fatalf("added contact = %+v", contact)
	}
	listed := resultText(t, callTool(t, s, ToolContactsList, nil))
	if !strings.Contains(string(listed), contact.ID) {
		t.Fatalf("list = %s", listed)
	}
	updated := callTool(t, s, ToolContactsUpdate, map[string]any{
		"id": contact.ID, "name": "Ana Maria", "phone": "999",
	})
	if !strings.Contains(string(resultText(t, updated)), `"updated":true`) {
		t.Fatalf("update = %s", resultText(t, updated))
	}
	listed = resultText(t, callTool(t, s, ToolContactsList, nil))
	if !strings.Contains(string(listed), "Ana Maria") || strings.Contains(string(listed), `"Phone":"123"`) {
		t.Fatalf("list after update = %s", listed)
	}
	deleted := callTool(t, s, ToolContactsDelete, map[string]any{"id": contact.ID})
	if !strings.Contains(string(resultText(t, deleted)), `"deleted":true`) {
		t.Fatalf("delete = %s", resultText(t, deleted))
	}

	lofts := resultText(t, callTool(t, s, ToolLofts, nil))
	var rows []store.Loft
	if err := json.Unmarshal(lofts, &rows); err != nil || len(rows) == 0 {
		t.Fatalf("lofts = %s, err = %v", lofts, err)
	}
	bound := callTool(t, s, ToolContactsAdd, map[string]any{
		"name": "Pombal", "entity": "loft", "entity_id": rows[0].ID,
	})
	if !strings.Contains(string(resultText(t, bound)), `"Entity":"loft"`) {
		t.Fatalf("loft contact = %s", resultText(t, bound))
	}

	for name, args := range map[string]map[string]any{
		"name":   {"name": "   "},
		"loft":   {"name": "Sem pombal", "entity": "loft", "entity_id": "missing"},
		"update": {"id": "missing", "name": "Ninguém"},
		"delete": {"id": "missing"},
	} {
		tool := ToolContactsAdd
		if strings.HasPrefix(name, "update") {
			tool = ToolContactsUpdate
		}
		if strings.HasPrefix(name, "delete") {
			tool = ToolContactsDelete
		}
		if msg := callToolFails(t, s, tool, args); msg == "" {
			t.Fatalf("%s did not report a failure", name)
		}
	}
}

// Typical case: the tree tool walks ancestors and descendants from a ring.
// Limit case: omitted direction and generations use the documented defaults.
// Invalid case: bad direction, depth and ring are rejected by the service.
func TestToolFamilyTree(t *testing.T) {
	s := seededServer(t)
	child := subjectRing(t, s, true)
	birds, err := service.Pigeons(s.dbPath, "")
	if err != nil {
		t.Fatal(err)
	}
	parent := ""
	for _, bird := range birds {
		if bird.Ring == child {
			parent = bird.SireID
			break
		}
	}
	if parent == "" {
		t.Fatal("sample subject has no sire")
	}
	var parentRing string
	for _, bird := range birds {
		if bird.ID == parent {
			parentRing = bird.Ring
		}
	}
	if parentRing == "" {
		t.Fatal("sire has no ring")
	}

	asc := callTool(t, s, ToolFamilyTree, map[string]any{
		"ring": child, "direction": "asc", "generations": 3,
	})
	var tree struct {
		Direction   string                `json:"Direction"`
		Generations int                   `json:"Generations"`
		Entries     []store.PedigreeEntry `json:"Entries"`
		COI         float64               `json:"COI"`
	}
	if err := json.Unmarshal(resultText(t, asc), &tree); err != nil {
		t.Fatal(err)
	}
	if tree.Direction != "asc" || tree.Generations != 3 || len(tree.Entries) == 0 {
		t.Fatalf("tree = %+v", tree)
	}
	desc := callTool(t, s, ToolFamilyTree, map[string]any{
		"ring": parentRing, "direction": "desc", "generations": 3,
	})
	if !strings.Contains(string(resultText(t, desc)), `"Direction":"desc"`) {
		t.Fatalf("descendants = %s", resultText(t, desc))
	}
	limit := callTool(t, s, ToolFamilyTree, map[string]any{"ring": child})
	if !strings.Contains(string(resultText(t, limit)), `"Generations":4`) {
		t.Fatalf("default tree = %s", resultText(t, limit))
	}

	for name, args := range map[string]map[string]any{
		"direction": {"ring": child, "direction": "sideways", "generations": 3},
		"depth":     {"ring": child, "generations": 2},
		"ring":      {"ring": "POR 99 9999999", "generations": 3},
	} {
		if msg := callToolFails(t, s, ToolFamilyTree, args); msg == "" {
			t.Fatalf("%s did not report a failure", name)
		}
	}
}

func pngData(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 20), G: uint8(y * 40), B: 120, A: 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// Typical case: a base64 PNG is resized, compressed and attached to a ring.
// Limit case: a 1×1 image is accepted. Invalid case: malformed base64, a
// non-image payload and an unknown ring are rejected without a file.
func TestToolPhotoImport(t *testing.T) {
	s := seededServer(t)
	ring := subjectRing(t, s, false)
	data := pngData(t, 8, 4)
	args := map[string]any{
		"ring": ring, "name": "pombo.png", "data_base64": base64.StdEncoding.EncodeToString(data),
	}
	imported := callTool(t, s, ToolPhotoImport, args)
	var result struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Width       int    `json:"width"`
		Height      int    `json:"height"`
		InputBytes  int    `json:"input_bytes"`
		OutputBytes int    `json:"output_bytes"`
	}
	if err := json.Unmarshal(resultText(t, imported), &result); err != nil {
		t.Fatal(err)
	}
	if result.ID == "" || result.Name != "pombo.png" || result.Width < 1 ||
		result.Height < 1 || result.Width > 219 || result.Height > 219 ||
		result.InputBytes != len(data) || result.OutputBytes < 1 {
		t.Fatalf("import = %+v", result)
	}
	small := pngData(t, 1, 1)
	tiny := callTool(t, s, ToolPhotoImport, map[string]any{
		"ring": ring, "name": "um.png", "data_base64": base64.StdEncoding.EncodeToString(small),
	})
	if !strings.Contains(string(resultText(t, tiny)), `"width":1`) {
		t.Fatalf("1x1 import = %s", resultText(t, tiny))
	}

	invalid := []map[string]any{
		{"ring": ring, "name": "ruim.png", "data_base64": "%%%"},
		{"ring": ring, "name": "texto.png", "data_base64": base64.StdEncoding.EncodeToString([]byte("not an image"))},
		{"ring": ring, "name": "vazio.png", "data_base64": ""},
		{"ring": "POR 99 9999999", "name": "pombo.png", "data_base64": base64.StdEncoding.EncodeToString(data)},
	}
	for _, args := range invalid {
		if msg := callToolFails(t, s, ToolPhotoImport, args); !strings.Contains(msg, "imagem") &&
			!strings.Contains(msg, "vazio") && !strings.Contains(msg, "encontrado") {
			t.Fatalf("photo error = %q", msg)
		}
	}
}

// Typical case: pedigree and flyer are generated, recorded and listed as two
// different kinds, both A4. Limit case: an omitted template uses the default.
// Invalid case: wrong template kinds, bad depth and unknown rings fail.
func TestToolDocuments(t *testing.T) {
	s := seededServer(t)
	ring := subjectRing(t, s, true)
	before := resultText(t, callTool(t, s, ToolDocumentsList, map[string]any{"ring": ring}))
	if string(before) != "null" && string(before) != "[]" {
		t.Fatalf("initial documents = %s", before)
	}

	pedigree := callTool(t, s, ToolDocumentPedigree, map[string]any{
		"ring": ring, "template": "pedigree-3", "generations": 3,
	})
	var record documentResult
	if err := json.Unmarshal(resultText(t, pedigree), &record); err != nil {
		t.Fatal(err)
	}
	if record.Kind != "pedigree" || record.Template != "pedigree-3" ||
		record.Bytes < 1000 || len(record.SHA256) != 64 {
		t.Fatalf("pedigree record = %+v", record)
	}
	flyer := callTool(t, s, ToolDocumentFlyer, map[string]any{"ring": ring})
	var flyerRecord documentResult
	if err := json.Unmarshal(resultText(t, flyer), &flyerRecord); err != nil {
		t.Fatal(err)
	}
	if flyerRecord.Kind != "flyer" || flyerRecord.Template != "flyer-a4" || flyerRecord.Bytes < 1000 {
		t.Fatalf("flyer record = %+v", flyerRecord)
	}
	for _, item := range []documentResult{record, flyerRecord} {
		pdf, err := os.ReadFile(filepath.Join(filepath.Dir(s.dbPath), item.Path))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(pdf, []byte("/MediaBox [ 0 0 595.00 842.00 ]")) {
			t.Fatalf("document %s is not A4", item.ID)
		}
	}
	listed := resultText(t, callTool(t, s, ToolDocumentsList, map[string]any{"ring": ring}))
	if !strings.Contains(string(listed), "pedigree-3") || !strings.Contains(string(listed), "flyer-a4") {
		t.Fatalf("documents of ring = %s", listed)
	}
	all := resultText(t, callTool(t, s, ToolDocumentsList, nil))
	if strings.Count(string(all), `"Kind"`) != 2 {
		t.Fatalf("all documents = %s", all)
	}
	defaultPedigree := callTool(t, s, ToolDocumentPedigree, map[string]any{"ring": ring})
	if !strings.Contains(string(resultText(t, defaultPedigree)), `"template":"pedigree-4"`) {
		t.Fatalf("default pedigree = %s", resultText(t, defaultPedigree))
	}

	for name, call := range map[string]struct {
		tool string
		args map[string]any
	}{
		"wrong pedigree template": {ToolDocumentPedigree, map[string]any{"ring": ring, "template": "flyer-a4"}},
		"wrong flyer template":    {ToolDocumentFlyer, map[string]any{"ring": ring, "template": "pedigree-4"}},
		"depth":                   {ToolDocumentPedigree, map[string]any{"ring": ring, "generations": 2}},
		"ring":                    {ToolDocumentFlyer, map[string]any{"ring": "POR 99 9999999"}},
	} {
		if msg := callToolFails(t, s, call.tool, call.args); !strings.Contains(msg, "modelo") &&
			!strings.Contains(msg, "gerações") && !strings.Contains(msg, "encontrado") {
			t.Fatalf("%s error = %q", name, msg)
		}
	}
}

// Typical case: lofts, pigeons, parent links, CSV round-trip and the breeding
// chain all run through the MCP surface the assistant uses.
func TestToolPigeonAndBreedingSurface(t *testing.T) {
	s := testServer(t, "pt-PT")
	loftText := callTool(t, s, ToolLoftsAdd, map[string]any{"name": "Norte", "owner": "Ana"})
	var loft store.Loft
	if err := json.Unmarshal(resultText(t, loftText), &loft); err != nil {
		t.Fatal(err)
	}
	male := store.Pigeon{}
	if err := json.Unmarshal(resultText(t, callTool(t, s, ToolPigeonsAdd, map[string]any{
		"ring": "POR 24 7900001", "name": "Macho", "sex": "M", "loft_id": loft.ID,
	})), &male); err != nil {
		t.Fatal(err)
	}
	female := store.Pigeon{}
	if err := json.Unmarshal(resultText(t, callTool(t, s, ToolPigeonsAdd, map[string]any{
		"ring": "POR 24 7900002", "name": "Fêmea", "sex": "F", "loft_id": loft.ID,
	})), &female); err != nil {
		t.Fatal(err)
	}
	child := store.Pigeon{}
	if err := json.Unmarshal(resultText(t, callTool(t, s, ToolPigeonsAdd, map[string]any{
		"ring": "POR 24 7900003", "name": "Filho", "sex": "?", "loft_id": loft.ID,
	})), &child); err != nil {
		t.Fatal(err)
	}
	callTool(t, s, ToolPigeonsParents, map[string]any{
		"ring": child.Ring, "sire_ring": male.Ring, "dam_ring": female.Ring,
	})
	links := resultText(t, callTool(t, s, ToolPigeons, map[string]any{"query": child.Ring}))
	var listed []store.Pigeon
	if err := json.Unmarshal(links, &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].SireID != male.ID || listed[0].DamID != female.ID {
		t.Fatalf("listed = %+v", listed)
	}
	callTool(t, s, ToolPigeonsUpdate, map[string]any{"ring": child.Ring, "name": "Filho II"})

	exported := resultText(t, callTool(t, s, ToolPigeonsExport, nil))
	var bundle struct {
		DataBase64 string `json:"data_base64"`
	}
	if err := json.Unmarshal(exported, &bundle); err != nil || bundle.DataBase64 == "" {
		t.Fatalf("export = %s, %v", exported, err)
	}
	other := testServer(t, "pt-PT")
	imported := callTool(t, other, ToolPigeonsImport, map[string]any{"data_base64": bundle.DataBase64})
	if !strings.Contains(string(resultText(t, imported)), `"Created":3`) {
		t.Fatalf("import = %s", resultText(t, imported))
	}

	pairText := callTool(t, s, ToolBreedingPlan, map[string]any{
		"season": "2026", "cock_id": male.ID, "hen_id": female.ID,
	})
	var pair store.BreedingPair
	if err := json.Unmarshal(resultText(t, pairText), &pair); err != nil {
		t.Fatal(err)
	}
	callTool(t, s, ToolBreedingActivate, map[string]any{
		"id": pair.ID, "nest": "Ninho A", "start_date": "2026-03-01",
	})
	clutchText := callTool(t, s, ToolBreedingClutch, map[string]any{
		"pair_id": pair.ID, "eggs": 2, "lay_date": "2026-03-05",
	})
	var clutch store.Clutch
	if err := json.Unmarshal(resultText(t, clutchText), &clutch); err != nil {
		t.Fatal(err)
	}
	chicks := callTool(t, s, ToolBreedingOffspring, map[string]any{
		"clutch_id": clutch.ID, "hatch_date": "2026-03-20",
		"rings": []any{"POR 24 7900004", "POR 24 7900005"},
	})
	var hatched []store.Pigeon
	if err := json.Unmarshal(resultText(t, chicks), &hatched); err != nil || len(hatched) != 2 {
		t.Fatalf("offspring = %s, %v", resultText(t, chicks), err)
	}
	report := resultText(t, callTool(t, s, ToolBreedingFertility, nil))
	if !strings.Contains(string(report), `"Hatched":2`) {
		t.Fatalf("fertility = %s", report)
	}
	if _, err := service.BreedingPairs(s.dbPath); err != nil {
		t.Fatal(err)
	}
}

// Invalid case: a missing loft, a missing pigeon and a bad CSV payload are
// rejected by the tools, not silently accepted.
func TestToolPigeonSurfaceInvalid(t *testing.T) {
	s := testServer(t, "pt-PT")
	if msg := callToolFails(t, s, ToolPigeonsAdd, map[string]any{"ring": "POR 24 7900010"}); msg == "" {
		t.Fatal("pigeon without a loft was accepted")
	}
	if msg := callToolFails(t, s, ToolPigeonsParents, map[string]any{
		"ring": "POR 24 0000000", "sire_ring": "POR 24 0000001",
	}); msg == "" {
		t.Fatal("missing pigeon was accepted")
	}
	if msg := callToolFails(t, s, ToolPigeonsImport, map[string]any{"data_base64": "texto"}); msg == "" {
		t.Fatal("bad CSV payload was accepted")
	}
}

// The UI catalogue is exposed to the assistant and audits cleanly.
func TestToolUIManifestAndAudit(t *testing.T) {
	s := testServer(t, "pt-PT")
	var manifest struct {
		Menus []menuGroupView     `json:"menus"`
		Tabs  []map[string]string `json:"tabs"`
		Cards []map[string]string `json:"cards"`
	}
	if err := json.Unmarshal(resultText(t, callTool(t, s, ToolUIManifest, nil)), &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Menus) != 5 || len(manifest.Tabs) != 7 || len(manifest.Cards) != 4 {
		t.Fatalf("manifest = %d menus, %d tabs, %d cards", len(manifest.Menus), len(manifest.Tabs), len(manifest.Cards))
	}
	var audit struct {
		OK      bool     `json:"ok"`
		Issues  []string `json:"issues"`
		Actions int      `json:"actions"`
	}
	if err := json.Unmarshal(resultText(t, callTool(t, s, ToolUIAudit, nil)), &audit); err != nil {
		t.Fatal(err)
	}
	if !audit.OK || len(audit.Issues) != 0 || audit.Actions == 0 {
		t.Fatalf("audit = %+v", audit)
	}
}

// The assistant can store free-text parents and pass the flyer wizard options
// through the MCP surface. Limit case: an empty origin clears the field.
func TestToolPigeonOriginsAndFlyerOptions(t *testing.T) {
	s := seededServer(t)
	ring := subjectRing(t, s, true)
	callTool(t, s, ToolPigeonsUpdate, map[string]any{
		"ring": ring, "sire_origin": "Campeão do Norte", "dam_origin": "Alemanha",
	})
	birds, err := service.Pigeons(s.dbPath, ring)
	if err != nil || len(birds) != 1 {
		t.Fatalf("pigeons = %+v, %v", birds, err)
	}
	if birds[0].SireID != "" || birds[0].DamID != "" ||
		birds[0].SireOrigin != "Campeão do Norte" || birds[0].DamOrigin != "Alemanha" {
		t.Fatalf("origins not stored: %+v", birds[0])
	}
	callTool(t, s, ToolPigeonsUpdate, map[string]any{"ring": ring, "sire_origin": ""})
	birds, _ = service.Pigeons(s.dbPath, ring)
	if len(birds) != 1 || birds[0].SireOrigin != "" || birds[0].DamOrigin != "Alemanha" {
		t.Fatalf("origin clear = %+v", birds)
	}

	lofts, err := service.Lofts(s.dbPath)
	if err != nil || len(lofts) == 0 {
		t.Fatalf("lofts = %+v, %v", lofts, err)
	}
	var added store.Pigeon
	if err := json.Unmarshal(resultText(t, callTool(t, s, ToolPigeonsAdd, map[string]any{
		"ring": "POR 24 9100002", "name": "Externo", "sex": "?", "loft_id": lofts[0].ID,
		"sire_origin": "Pai sem registo", "dam_origin": "Mãe sem registo",
	})), &added); err != nil {
		t.Fatal(err)
	}
	if added.SireOrigin != "Pai sem registo" || added.DamOrigin != "Mãe sem registo" {
		t.Fatalf("added origins = %+v", added)
	}

	var result documentResult
	if err := json.Unmarshal(resultText(t, callTool(t, s, ToolDocumentFlyer, map[string]any{
		"ring": ring, "generations": 4, "contacts": []string{"Base"},
	})), &result); err != nil {
		t.Fatal(err)
	}
	if result.Kind != "flyer" || result.Bytes < 1000 {
		t.Fatalf("flyer result = %+v", result)
	}
	docs, err := service.Documents(s.dbPath, birds[0].Ring)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, doc := range docs {
		if doc.Kind == "flyer" && strings.Contains(doc.Params, `"generations":4`) &&
			strings.Contains(doc.Params, `"contact_lines":["Base"]`) {
			found = true
		}
	}
	if !found {
		t.Fatalf("flyer options not recorded: %+v", docs)
	}
}

// The self test covers the full data path on a throwaway database.
func TestToolSelfTest(t *testing.T) {
	s := testServer(t, "pt-PT")
	var result struct {
		OK    bool           `json:"ok"`
		Steps []selfTestStep `json:"steps"`
	}
	if err := json.Unmarshal(resultText(t, callTool(t, s, ToolSelfTest, nil)), &result); err != nil {
		t.Fatal(err)
	}
	if !result.OK || len(result.Steps) != 7 {
		t.Fatalf("self test = %+v", result)
	}
	for _, step := range result.Steps {
		if !step.OK {
			t.Fatalf("step %q: %s", step.Name, step.Error)
		}
	}
}
