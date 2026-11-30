// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/store"
)

// redirectFlyerExports points the export seam at a temporary directory.
func redirectFlyerExports(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	original := flyerExportsDir
	flyerExportsDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { flyerExportsDir = original })
	return dir
}

// Typical case: the flyer tab lists the stored birds and the save action
// exports an A4 PDF that is also recorded with the flyer kind.
func TestFlyerViewWritesA4AndRecords(t *testing.T) {
	dir := redirectFlyerExports(t)
	db := seededDB(t)
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	view := flyerTab(w, cat, db)
	waitDone(t, view.refresh())
	if len(view.Subject.Options) != 20 || view.selected == "" {
		t.Fatalf("subjects = %d, selected = %q", len(view.Subject.Options), view.selected)
	}

	waitDone(t, view.generate("save"))
	out := filepath.Join(dir, "flyer.pdf")
	pdf, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) ||
		!bytes.Contains(pdf, []byte("/MediaBox [ 0 0 595.00 842.00 ]")) {
		t.Fatal("flyer is not one A4 page")
	}

	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	records, err := s.Documents("")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Kind != store.DocumentFlyer {
		t.Fatalf("records = %+v", records)
	}
}

// Limit case: an empty database offers no subject and the action reports the
// empty state without writing a file.
func TestFlyerViewEmptyDatabase(t *testing.T) {
	dir := redirectFlyerExports(t)
	cat := i18n.New("pt-PT")
	view := flyerTab(test.NewWindow(nil), cat, filepath.Join(t.TempDir(), "empty.sqlite"))
	waitDone(t, view.refresh())
	if len(view.Subject.Options) != 0 || view.selected != "" {
		t.Fatalf("subjects = %v, selected = %q", view.Subject.Options, view.selected)
	}
	waitDone(t, view.generate("save"))
	if _, err := os.Stat(filepath.Join(dir, "flyer.pdf")); !os.IsNotExist(err) {
		t.Fatalf("empty selection wrote a file: %v", err)
	}
}

// Invalid case: a failing export seam surfaces the error through the worker
// and leaves no file behind.
func TestFlyerViewExportFailure(t *testing.T) {
	original := flyerExportsDir
	flyerExportsDir = func() (string, error) { return "", errors.New("sem exports") }
	t.Cleanup(func() { flyerExportsDir = original })

	view := flyerTab(test.NewWindow(nil), i18n.New("pt-PT"), seededDB(t))
	waitDone(t, view.refresh())
	if _, err := view.write(); err == nil || !strings.Contains(err.Error(), "sem exports") {
		t.Fatalf("error = %v", err)
	}
}
