// SPDX-License-Identifier: MIT

package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Typical case: data always lives in ColumGoData beside the executable, on
// both target layouts, and the per-user OS variables are ignored.
func TestDataDirBesideExecutable(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	for _, name := range []string{"columgo", "ColumGo.exe"} {
		got, err := dataDir(filepath.Join(dir, "app", name))
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join(dir, "app", "ColumGoData"); got != want {
			t.Fatalf("%s: DataDir = %q, want %q", name, got, want)
		}
	}
	got, err := DataDir()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got) != DataFolder {
		t.Fatalf("DataDir = %q", got)
	}
}

// Limit case: a relative executable path is resolved, and a path with a
// parent component is cleaned. Invalid case: an empty path is rejected instead
// of resolving against the working directory.
func TestDataDirLimits(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	got, err := dataDir("columgo")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(wd, DataFolder); got != want {
		t.Fatalf("relative = %q, want %q", got, want)
	}
	got, err = dataDir(filepath.Join(dir, "bin", "..", "columgo"))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, DataFolder); got != want {
		t.Fatalf("cleaned = %q, want %q", got, want)
	}
	if _, err := dataDir(""); err == nil {
		t.Fatal("empty executable path was accepted")
	}
}

func TestExportsDirIsCreated(t *testing.T) {
	data, err := DataDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(data) })
	dir, err := ExportsDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(data, "exports"); dir != want {
		t.Fatalf("ExportsDir = %q, want %q", dir, want)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("exports directory missing: %v", err)
	}
}

// Typical case: the GUI toolkit's config and cache directories move inside the
// data folder on Linux and Windows. Invalid case: an empty data folder fails
// without touching the process environment.
func TestRedirectUserDirs(t *testing.T) {
	dir := t.TempDir()
	linux := userDirsEnv(dir, "linux")
	if linux["XDG_CONFIG_HOME"] != filepath.Join(dir, "config") ||
		linux["XDG_CACHE_HOME"] != filepath.Join(dir, "cache") {
		t.Fatalf("linux env = %v", linux)
	}
	windows := userDirsEnv(dir, "windows")
	if windows["USERPROFILE"] != dir ||
		windows["LOCALAPPDATA"] != filepath.Join(dir, "cache") {
		t.Fatalf("windows env = %v", windows)
	}
	if runtime.GOOS != "windows" {
		t.Setenv("XDG_CONFIG_HOME", "unchanged")
		t.Setenv("XDG_CACHE_HOME", "unchanged")
		if err := RedirectUserDirs(""); err == nil {
			t.Fatal("empty data folder was accepted")
		}
		if os.Getenv("XDG_CONFIG_HOME") != "unchanged" || os.Getenv("XDG_CACHE_HOME") != "unchanged" {
			t.Fatalf("env changed on invalid input: %q %q", os.Getenv("XDG_CONFIG_HOME"), os.Getenv("XDG_CACHE_HOME"))
		}
		if err := RedirectUserDirs(dir); err != nil {
			t.Fatal(err)
		}
		if os.Getenv("XDG_CONFIG_HOME") != linux["XDG_CONFIG_HOME"] ||
			os.Getenv("XDG_CACHE_HOME") != linux["XDG_CACHE_HOME"] {
			t.Fatalf("env not redirected: %q %q", os.Getenv("XDG_CONFIG_HOME"), os.Getenv("XDG_CACHE_HOME"))
		}
		for _, dir := range []string{linux["XDG_CONFIG_HOME"], linux["XDG_CACHE_HOME"]} {
			if info, err := os.Stat(dir); err != nil || !info.IsDir() {
				t.Fatalf("redirected directory %q missing: %v", dir, err)
			}
		}
		if cfg, err := os.UserConfigDir(); err != nil || cfg != linux["XDG_CONFIG_HOME"] {
			t.Fatalf("UserConfigDir = %q, %v", cfg, err)
		}
		if cache, err := os.UserCacheDir(); err != nil || cache != linux["XDG_CACHE_HOME"] {
			t.Fatalf("UserCacheDir = %q, %v", cache, err)
		}
	} else {
		t.Setenv("USERPROFILE", "unchanged")
		t.Setenv("LOCALAPPDATA", "unchanged")
		if err := RedirectUserDirs(dir); err != nil {
			t.Fatal(err)
		}
		if home, err := os.UserHomeDir(); err != nil || home != dir {
			t.Fatalf("UserHomeDir = %q, %v", home, err)
		}
		if cache, err := os.UserCacheDir(); err != nil || cache != windows["LOCALAPPDATA"] {
			t.Fatalf("UserCacheDir = %q, %v", cache, err)
		}
	}
}
