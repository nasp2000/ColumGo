// SPDX-License-Identifier: MIT

package store

import (
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/i18n"
)

func hasIssue(row ImportRow, key string) bool {
	for _, issue := range row.Issues {
		if issue.Key == key {
			return true
		}
	}
	return false
}

// Typical case: a semicolon-separated file with a UTF-8 BOM and Portuguese
// headers. The suggested mapping is used unchanged and every row is written.
func TestCSVImportTypical(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	raw := "\xef\xbb\xbfAnilha;Nome;Sexo;Linhagem;Pombal;Data Nascimento;Notas\r\n" +
		"POR 24 1000001;Alcance;M;Linha A;Norte;2024-03-01;Voador\r\n" +
		"POR 24 1000002;Vento;F;Linha B;Norte;2024-04-02;Criado aqui\r\n"
	sheet, err := ParseCSV(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	m := SuggestMapping(sheet.Header)
	if m.Ring != 0 || m.Name != 1 || m.Sex != 2 || m.Strain != 3 ||
		m.Loft != 4 || m.BirthDate != 5 || m.Notes != 6 {
		t.Fatalf("suggested mapping = %+v", m)
	}
	req := ImportRequest{Sheet: *sheet, Mapping: m}
	preview, err := s.PreviewImport(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview) != 2 {
		t.Fatalf("preview = %+v", preview)
	}
	for i, want := range []struct {
		ring, name string
	}{
		{"POR 24 1000001", "Alcance"},
		{"POR 24 1000002", "Vento"},
	} {
		row := preview[i]
		if row.Line != i+2 || row.Ring != want.ring || row.Name != want.name ||
			!row.Valid || len(row.Issues) != 0 {
			t.Fatalf("preview row %d = %+v", i, row)
		}
	}

	report, err := s.ImportPigeons(req)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 2 || report.Imported != 2 || len(report.IDs) != 2 ||
		len(report.Rejected) != 0 {
		t.Fatalf("report = %+v", report)
	}
	bird, err := s.GetPigeon(report.IDs[0])
	if err != nil {
		t.Fatal(err)
	}
	if bird.Name != "Alcance" || bird.Sex != "M" || bird.Strain != "Linha A" ||
		bird.LoftID != loft.ID || bird.BirthDate != "2024-03-01" ||
		bird.Notes != "Voador" || bird.Ring != "POR 2024 1000001" {
		t.Fatalf("imported bird = %+v", bird)
	}
}

// Alternative mapping: the suggested ring, sex and loft columns are kept but
// the name column has an unusual header and is mapped by the user. The loft
// column names each loft by name rather than by internal id.
func TestCSVImportAlternativeMapping(t *testing.T) {
	s, _ := tempDB(t)
	north, err := s.CreateLoft(LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	south, err := s.CreateLoft(LoftInput{Name: "Sul"})
	if err != nil {
		t.Fatal(err)
	}
	raw := "Codigo;Designacao;Anilha;Sexo;Pombal\n" +
		"A1;Relampago;POR 24 2000001;M;Sul\n" +
		"A2;Nuvem;POR 24 2000002;?;Norte\n"
	sheet, err := ParseCSV(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	m := SuggestMapping(sheet.Header)
	if m.Ring != 2 || m.Sex != 3 || m.Loft != 4 || m.Name != -1 {
		t.Fatalf("suggested mapping = %+v", m)
	}
	m.Name = 1
	req := ImportRequest{Sheet: *sheet, Mapping: m}
	preview, err := s.PreviewImport(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview) != 2 || preview[0].Name != "Relampago" ||
		preview[1].Name != "Nuvem" || !preview[0].Valid || !preview[1].Valid {
		t.Fatalf("preview with user mapping = %+v", preview)
	}

	report, err := s.ImportPigeons(req)
	if err != nil {
		t.Fatal(err)
	}
	if report.Imported != 2 || report.Total != 2 {
		t.Fatalf("report = %+v", report)
	}
	first, err := s.GetPigeon(report.IDs[0])
	if err != nil || first.Name != "Relampago" || first.LoftID != south.ID || first.Sex != "M" {
		t.Fatalf("first bird = %+v, %v", first, err)
	}
	second, err := s.GetPigeon(report.IDs[1])
	if err != nil || second.Name != "Nuvem" || second.LoftID != north.ID || second.Sex != "?" {
		t.Fatalf("second bird = %+v, %v", second, err)
	}
}

// Invalid case: each bad row has its own reason, valid rows still go through,
// and the reasons render in both catalogues.
func TestCSVImportRejectsInvalidRows(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 9000009"}); err != nil {
		t.Fatal(err)
	}
	raw := "Anilha;Nome;Sexo;Pombal\n" +
		";Sem Anilha;M;Norte\n" +
		"ABC;Malformada;M;Norte\n" +
		"POR 24 3000001;Sem Pombal;M;Inexistente\n" +
		"POR 24 3000002;Sexo Errado;X;Norte\n" +
		"POR 24 9000009;Ja Existe;M;Norte\n" +
		"POR 24 3000003;Repetida;M;Norte\n" +
		"POR 24 3000003;Repetida;M;Norte\n" +
		"POR 24 3000004;Curta;M\n" +
		"POR 24 3000005;Boa;F;Norte\n"
	sheet, err := ParseCSV(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req := ImportRequest{Sheet: *sheet, Mapping: SuggestMapping(sheet.Header)}
	preview, err := s.PreviewImport(req)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]string{
		2: KeyRingRequired, 3: KeyRingInvalid, 4: KeyImportLoftMissing,
		5: KeySexInvalid, 6: KeyRingDuplicate, 8: KeyImportDuplicateInFile,
		9: KeyImportRowLength,
	}
	for i, row := range preview {
		line := i + 2
		if row.Line != line {
			t.Fatalf("preview line %d = %+v", line, row)
		}
		if key, bad := want[line]; bad {
			if !hasIssue(row, key) {
				t.Errorf("line %d issues = %+v, want %s", line, row.Issues, key)
			}
		} else if !row.Valid || len(row.Issues) != 0 {
			t.Errorf("line %d should be valid: %+v", line, row)
		}
	}

	report, err := s.ImportPigeons(req)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 9 || report.Imported != 2 || len(report.Rejected) != 7 ||
		len(report.IDs) != 2 {
		t.Fatalf("report = %+v", report)
	}
	pt, en := i18n.New("pt-PT"), i18n.New("en")
	seen := make(map[string]bool)
	for _, row := range report.Rejected {
		for _, issue := range row.Issues {
			if got := issue.Text(pt); got == issue.Key {
				t.Errorf("line %d: no Portuguese text for %s", row.Line, issue.Key)
			}
			if got := issue.Text(en); got == issue.Key {
				t.Errorf("line %d: no English text for %s", row.Line, issue.Key)
			}
			seen[issue.Key] = true
		}
	}
	for _, key := range []string{KeyRingRequired, KeyRingInvalid, KeyImportLoftMissing,
		KeySexInvalid, KeyRingDuplicate, KeyImportDuplicateInFile, KeyImportRowLength} {
		if !seen[key] {
			t.Errorf("missing rejection reason %s", key)
		}
	}
	if pt.T(KeyImportDuplicateInFile) == en.T(KeyImportDuplicateInFile) {
		t.Fatal("the two catalogues must render different languages")
	}
	var count int
	if err := s.DB().QueryRow(`SELECT count(*) FROM pigeon`).Scan(&count); err != nil || count != 3 {
		t.Fatalf("pigeon rows = %d, %v", count, err)
	}
}

// Boundary case: an empty file, a missing ring mapping, an unknown default
// loft, no data rows and an empty loft cell are all rejected before writing.
func TestCSVImportGlobalErrors(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseCSV(strings.NewReader("  \n")); errorKey(t, err) != KeyImportEmpty {
		t.Fatal("an empty file must be rejected")
	}
	sheet, err := ParseCSV(strings.NewReader("Anilha;Nome\nPOR 24 4000001;Ok\n"))
	if err != nil {
		t.Fatal(err)
	}
	m := SuggestMapping(sheet.Header)
	if m.Loft != -1 {
		t.Fatalf("unexpected loft mapping: %+v", m)
	}
	unmapped := m
	unmapped.Ring = -1
	if _, err := s.PreviewImport(ImportRequest{Sheet: *sheet, Mapping: unmapped, LoftID: loft.ID}); errorKey(t, err) != KeyImportMappingMissing {
		t.Fatal("a missing ring mapping must be rejected")
	}
	if _, err := s.PreviewImport(ImportRequest{Sheet: *sheet, Mapping: m, LoftID: "ausente"}); errorKey(t, err) != KeyImportLoftMissing {
		t.Fatal("an unknown default loft must be rejected")
	}
	empty := CSVSheet{Header: []string{"Anilha", "Pombal"}}
	if _, err := s.PreviewImport(ImportRequest{Sheet: empty, Mapping: m, LoftID: loft.ID}); errorKey(t, err) != KeyImportEmpty {
		t.Fatal("a header-only file must be rejected")
	}

	withCell, err := ParseCSV(strings.NewReader("Anilha;Pombal\nPOR 24 4000002;\n"))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := s.PreviewImport(ImportRequest{
		Sheet: *withCell, Mapping: SuggestMapping(withCell.Header),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Valid || !hasIssue(rows[0], KeyImportLoftMissing) {
		t.Fatalf("empty loft cell = %+v", rows)
	}
	var count int
	if err := s.DB().QueryRow(`SELECT count(*) FROM pigeon`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("preview wrote %d rows, %v", count, err)
	}
}
