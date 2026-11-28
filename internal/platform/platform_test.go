// SPDX-License-Identifier: MIT

package platform

import (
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
