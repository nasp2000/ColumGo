// SPDX-License-Identifier: MIT

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDataDirUsesXDG(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir, err := DataDir()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(dir) != "columgo" {
		t.Fatalf("DataDir = %q", dir)
	}
}

func TestExportsDirIsCreated(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", base)
	dir, err := ExportsDir()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(dir) != "exports" {
		t.Fatalf("ExportsDir = %q", dir)
	}
}

// Typical case: the marker shipped in a portable archive selects a data
// directory beside the executable, ahead of any per-user setting.
func TestDataDirPrefersPortableMarker(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	marker := filepath.Join(dir, PortableMarker)
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := dataDir(filepath.Join(dir, "columgo"), "linux")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "ColumGoData"); got != want {
		t.Fatalf("DataDir = %q, want %q", got, want)
	}
}

// Limit case: an absent marker keeps the per-user location, and an empty
// executable path is never treated as a portable package. Invalid case: a
// directory named like the marker is ignored instead of hijacking the layout.
func TestDataDirFallsBackWithoutMarker(t *testing.T) {
	dir := t.TempDir()
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", base)
	exe := filepath.Join(dir, "columgo")

	got, err := dataDir(exe, "linux")
	if err != nil || got != filepath.Join(base, "columgo") {
		t.Fatalf("without marker: %q, %v", got, err)
	}
	got, err = dataDir("", "linux")
	if err != nil || got != filepath.Join(base, "columgo") {
		t.Fatalf("without executable: %q, %v", got, err)
	}
	if err := os.Mkdir(filepath.Join(dir, PortableMarker), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err = dataDir(exe, "linux")
	if err != nil || got != filepath.Join(base, "columgo") {
		t.Fatalf("directory marker: %q, %v", got, err)
	}
}

// Typical and limit case: the Windows directories keep working for installed
// copies, with LOCALAPPDATA preferred over APPDATA. Invalid case: neither
// variable is set, so the caller gets a clear error instead of a home path.
func TestDataDirWindowsLayouts(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "ColumGo.exe")
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	got, err := dataDir(exe, "windows")
	if err != nil || got != filepath.Join(os.Getenv("LOCALAPPDATA"), "ColumGo") {
		t.Fatalf("LOCALAPPDATA: %q, %v", got, err)
	}
	t.Setenv("LOCALAPPDATA", "")
	got, err = dataDir(exe, "windows")
	if err != nil || got != filepath.Join(os.Getenv("APPDATA"), "ColumGo") {
		t.Fatalf("APPDATA: %q, %v", got, err)
	}
	t.Setenv("APPDATA", "")
	if _, err := dataDir(exe, "windows"); err == nil {
		t.Fatal("missing Windows data variables were accepted")
	}
}

// Typical case for a published Windows zip: the shipped marker wins even when
// the per-user directories are set, so the data is created beside the exe.
func TestDataDirWindowsPortableMarker(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	marker := filepath.Join(dir, PortableMarker)
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := dataDir(filepath.Join(dir, "ColumGo.exe"), "windows")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "ColumGoData"); got != want {
		t.Fatalf("DataDir = %q, want %q", got, want)
	}
}
