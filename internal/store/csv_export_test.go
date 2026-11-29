// SPDX-License-Identifier: MIT

package store

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func headerIs(t *testing.T, got []string) {
	t.Helper()
	if strings.Join(got, ";") != strings.Join(CSVColumns, ";") {
		t.Fatalf("header = %q, want %q", got, CSVColumns)
	}
}

type failingWriter struct{}

func (failingWriter) Write(p []byte) (int, error) { return 0, errors.New("write failed") }

// Typical case: import a file, export the loft, import the exported file into
// another database and confirm the birds and the file itself are unchanged.
func TestCSVExportRoundTrip(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	if got := SuggestMapping(CSVColumns); got != (ColumnMapping{
		Ring: 0, Name: 1, Sex: 2, Strain: 3,
		Loft: 4, BirthDate: 5, Colour: 6, Notes: 7,
	}) {
		t.Fatalf("mapping of exported columns = %+v", got)
	}
	raw := "Anilha;Nome;Sexo;Linhagem;Pombal;Data Nascimento;Cor;Notas\n" +
		"POR 24 1000001;Alcance;M;Linha A;Norte;2024-03-01;Azul;Voador\n" +
		"POR 24 1000002;Vento;F;Linha B;Norte;2024-04-02;Branco;Criado aqui\n" +
		"POR 24 1000003;Nuvem;?;;Norte;;Cinzento;\n"
	sheet, err := ParseCSV(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	report, err := s.ImportPigeons(ImportRequest{Sheet: *sheet, Mapping: SuggestMapping(sheet.Header)})
	if err != nil {
		t.Fatal(err)
	}
	if report.Imported != 3 {
		t.Fatalf("imported = %d, %+v", report.Imported, report.Rejected)
	}

	var out bytes.Buffer
	if err := s.ExportCSV(&out, PigeonFilter{LoftID: loft.ID}); err != nil {
		t.Fatal(err)
	}
	round, err := ParseCSV(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	headerIs(t, round.Header)
	if len(round.Rows) != 3 {
		t.Fatalf("exported rows = %+v", round.Rows)
	}
	if got := strings.Join(round.Rows[0], ";"); got != "POR 2024 1000001;Alcance;M;Linha A;Norte;2024-03-01;Azul;Voador" {
		t.Fatalf("first exported row = %q", got)
	}
	if got := strings.Join(round.Rows[2], ";"); got != "POR 2024 1000003;Nuvem;?;;Norte;;Cinzento;" {
		t.Fatalf("third exported row = %q", got)
	}

	other, _ := tempDB(t)
	otherLoft, err := other.CreateLoft(LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	again, err := other.ImportPigeons(ImportRequest{
		Sheet: *round, Mapping: SuggestMapping(round.Header),
	})
	if err != nil {
		t.Fatal(err)
	}
	if again.Imported != 3 || len(again.Rejected) != 0 {
		t.Fatalf("second import = %+v", again)
	}
	for i, id := range report.IDs {
		before, err := s.GetPigeon(id)
		if err != nil {
			t.Fatal(err)
		}
		after, err := other.GetPigeon(again.IDs[i])
		if err != nil {
			t.Fatal(err)
		}
		if before.Ring != after.Ring || before.Name != after.Name ||
			before.Sex != after.Sex || before.Strain != after.Strain ||
			before.BirthDate != after.BirthDate || before.Colour != after.Colour ||
			before.Notes != after.Notes || after.LoftID != otherLoft.ID {
			t.Fatalf("bird %d before = %+v, after = %+v", i, before, after)
		}
	}

	var second bytes.Buffer
	if err := other.ExportCSV(&second, PigeonFilter{LoftID: otherLoft.ID}); err != nil {
		t.Fatal(err)
	}
	if second.String() != out.String() {
		t.Fatalf("round-trip changed the file:\n%q\n%q", out.String(), second.String())
	}
}

// Boundary case: an empty database, selection by loft, quoted fields and a
// filter that matches nothing still produce a well-formed file.
func TestCSVExportSelectionAndQuoting(t *testing.T) {
	s, _ := tempDB(t)
	var empty bytes.Buffer
	if err := s.ExportCSV(&empty, PigeonFilter{}); err != nil {
		t.Fatal(err)
	}
	blank, err := ParseCSV(bytes.NewReader(empty.Bytes()))
	if err != nil || len(blank.Rows) != 0 {
		t.Fatalf("empty export = %q, %v", empty.String(), err)
	}
	headerIs(t, blank.Header)

	north, err := s.CreateLoft(LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	south, err := s.CreateLoft(LoftInput{Name: "Sul"})
	if err != nil {
		t.Fatal(err)
	}
	one, err := s.CreatePigeon(PigeonInput{
		LoftID: north.ID, Ring: "POR 24 5000001", Name: `Um; "Dois"`,
		Colour: "Azul", Notes: "Linha A\nObservação",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePigeon(PigeonInput{
		LoftID: south.ID, Ring: "POR 24 5000002", Name: "Tres",
	}); err != nil {
		t.Fatal(err)
	}

	var selected bytes.Buffer
	if err := s.ExportCSV(&selected, PigeonFilter{LoftID: north.ID}); err != nil {
		t.Fatal(err)
	}
	rows, err := ParseCSV(bytes.NewReader(selected.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	headerIs(t, rows.Header)
	if len(rows.Rows) != 1 {
		t.Fatalf("selected rows = %+v", rows.Rows)
	}
	if rows.Rows[0][1] != one.Name || rows.Rows[0][4] != "Norte" ||
		rows.Rows[0][7] != one.Notes {
		t.Fatalf("quoted row = %+v", rows.Rows[0])
	}
	other, _ := tempDB(t)
	if _, err := other.CreateLoft(LoftInput{Name: "Norte"}); err != nil {
		t.Fatal(err)
	}
	preview, err := other.PreviewImport(ImportRequest{
		Sheet: *rows, Mapping: SuggestMapping(rows.Header),
	})
	if err != nil || len(preview) != 1 || !preview[0].Valid {
		t.Fatalf("quoted row does not import: %+v, %v", preview, err)
	}

	var all bytes.Buffer
	if err := s.ExportCSV(&all, PigeonFilter{}); err != nil {
		t.Fatal(err)
	}
	everything, err := ParseCSV(bytes.NewReader(all.Bytes()))
	if err != nil || len(everything.Rows) != 2 {
		t.Fatalf("all rows = %+v, %v", everything.Rows, err)
	}
	var none bytes.Buffer
	if err := s.ExportCSV(&none, PigeonFilter{LoftID: "ausente"}); err != nil {
		t.Fatal(err)
	}
	missing, err := ParseCSV(bytes.NewReader(none.Bytes()))
	if err != nil || len(missing.Rows) != 0 {
		t.Fatalf("unknown loft rows = %+v, %v", missing.Rows, err)
	}
	headerIs(t, missing.Header)
}

// Invalid case: a writer that fails surfaces the error instead of silently
// producing a truncated file.
func TestCSVExportWriterFailure(t *testing.T) {
	s, _ := tempDB(t)
	if err := s.ExportCSV(failingWriter{}, PigeonFilter{}); err == nil {
		t.Fatal("a failing writer must be reported")
	}
	loft, err := s.CreateLoft(LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 5000003"}); err != nil {
		t.Fatal(err)
	}
	if err := s.ExportCSV(failingWriter{}, PigeonFilter{}); err == nil {
		t.Fatal("a failing writer must be reported with rows present")
	}
}
