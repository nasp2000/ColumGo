// SPDX-License-Identifier: MIT

package store

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func seedDocumentBird(t *testing.T, s *Store, ring string) string {
	t.Helper()
	loft, err := s.CreateLoft(LoftInput{Name: "Documentos " + ring, Country: "PT"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: ring})
	if err != nil {
		t.Fatal(err)
	}
	return bird.ID
}

// Typical case: a recorded PDF is written beside the database with its
// checksum and can be found again from the pigeon.
func TestRecordDocumentRoundTrip(t *testing.T) {
	s, _ := tempDB(t)
	id := seedDocumentBird(t, s, "POR 24 7000501")
	data := []byte("%PDF-1.4\npedigree\n")
	rec, err := s.RecordDocument(DocumentInput{
		Kind: DocumentPedigree, TemplateID: "pedigree-3", EntityID: id,
		Params: `{"template":"pedigree-3","generations":3}`, Data: data,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Kind != DocumentPedigree || rec.TemplateID != "pedigree-3" || rec.EntityID != id {
		t.Fatalf("record = %+v", rec)
	}
	sum := sha256.Sum256(data)
	if rec.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("checksum = %q", rec.SHA256)
	}
	if !strings.HasPrefix(rec.Path, "documents/") || !strings.HasSuffix(rec.Path, ".pdf") {
		t.Fatalf("relative path = %q", rec.Path)
	}
	got, err := os.ReadFile(s.DocumentPath(rec))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Fatalf("stored data = %q", got)
	}

	list, err := s.Documents(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != rec.ID {
		t.Fatalf("documents = %+v", list)
	}
}

// Invalid inputs fail before a file is written, so the folder stays empty.
func TestRecordDocumentRejectsInvalidInput(t *testing.T) {
	s, dir := tempDB(t)
	id := seedDocumentBird(t, s, "POR 24 7000502")
	cases := []struct {
		name string
		in   DocumentInput
	}{
		{"kind", DocumentInput{Kind: "other", TemplateID: "pedigree-4", EntityID: id, Data: []byte("pdf")}},
		{"template", DocumentInput{Kind: DocumentPedigree, EntityID: id, Data: []byte("pdf")}},
		{"entity", DocumentInput{Kind: DocumentPedigree, TemplateID: "pedigree-4", EntityID: "nobody", Data: []byte("pdf")}},
		{"empty", DocumentInput{Kind: DocumentPedigree, TemplateID: "pedigree-4", EntityID: id}},
		{"params", DocumentInput{Kind: DocumentPedigree, TemplateID: "pedigree-4", EntityID: id, Params: "{", Data: []byte("pdf")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := s.RecordDocument(tc.in); err == nil {
				t.Fatalf("%s must fail", tc.name)
			}
		})
	}
	entries, err := os.ReadDir(filepath.Join(dir, "documents"))
	if err == nil && len(entries) != 0 {
		t.Fatalf("rejected input left files: %v", entries)
	}
}

// Typical and limit cases: the flyer kind is accepted with and without
// params, and both document kinds share one listing for the same pigeon.
func TestRecordFlyerDocument(t *testing.T) {
	s, _ := tempDB(t)
	id := seedDocumentBird(t, s, "POR 24 7000505")
	for _, tc := range []struct {
		kind   string
		params string
	}{
		{DocumentFlyer, `{"template":"flyer-a4"}`},
		{DocumentFlyer, ""},
		{DocumentPedigree, ""},
	} {
		rec, err := s.RecordDocument(DocumentInput{
			Kind: tc.kind, TemplateID: tc.kind + "-a4", EntityID: id,
			Params: tc.params, Data: []byte("%PDF-1.4\nflyer\n"),
		})
		if err != nil {
			t.Fatal(err)
		}
		if rec.Kind != tc.kind {
			t.Fatalf("recorded kind = %q, want %q", rec.Kind, tc.kind)
		}
	}
	list, err := s.Documents(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("documents = %d, want 3", len(list))
	}
}

// A pigeon only sees its own documents; an empty id lists all of them.
func TestDocumentsFilterByPigeon(t *testing.T) {
	s, _ := tempDB(t)
	first := seedDocumentBird(t, s, "POR 24 7000503")
	second := seedDocumentBird(t, s, "POR 24 7000504")
	for _, id := range []string{first, second} {
		if _, err := s.RecordDocument(DocumentInput{
			Kind: DocumentPedigree, TemplateID: "pedigree-4", EntityID: id,
			Data: []byte("%PDF-1.4\n"),
		}); err != nil {
			t.Fatal(err)
		}
	}
	one, err := s.Documents(first)
	if err != nil {
		t.Fatal(err)
	}
	if len(one) != 1 || one[0].EntityID != first {
		t.Fatalf("filtered documents = %+v", one)
	}
	all, err := s.Documents("")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("all documents = %+v", all)
	}
}
