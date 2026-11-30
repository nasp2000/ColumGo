// SPDX-License-Identifier: MIT

// Package platform contains the few operating system touches the application
// needs: where the data lives and how a document is opened or printed.
package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// PortableMarker is the file that turns on portable mode: when it sits next
// to the executable, the data lives beside the executable too.
const PortableMarker = "columgo.portable"

// DataDir returns the directory that holds the database and media. A marker
// beside the executable wins over the per-user location, so a portable archive
// keeps every byte beside the binaries without a setup step.
func DataDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	}
	return dataDir(exe, runtime.GOOS)
}

// dataDir is the testable core of DataDir: the executable path and the target
// operating system are supplied so both layouts can be checked on any host.
func dataDir(exe, goos string) (string, error) {
	if dir, ok := portableDir(exe); ok {
		return filepath.Join(dir, "ColumGoData"), nil
	}
	if goos == "windows" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			base = os.Getenv("APPDATA")
		}
		if base == "" {
			return "", fmt.Errorf("platform: LOCALAPPDATA is not set")
		}
		return filepath.Join(base, "ColumGo"), nil
	}
	if base := os.Getenv("XDG_DATA_HOME"); base != "" {
		return filepath.Join(base, "columgo"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("platform: locating the home directory: %w", err)
	}
	return filepath.Join(home, ".local", "share", "columgo"), nil
}

// ExportsDir is the folder where generated documents are written.
func ExportsDir() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	out := filepath.Join(dir, "exports")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", fmt.Errorf("platform: creating %s: %w", out, err)
	}
	return out, nil
}

// Open shows a file with the system default application.
func Open(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("cmd", "/c", "start", "", path).Start()
	case "darwin":
		return exec.Command("open", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}

// Print sends a document to the default printer.
//
// On Linux it uses CUPS (lp) with A4; on Windows it asks the shell to use the
// print verb of the associated PDF reader. When the system cannot print, the
// caller still has the file and can open it.
func Print(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("cmd", "/c", "start", "", "/p", path).Run()
	default:
		if _, err := exec.LookPath("lp"); err != nil {
			return fmt.Errorf("platform: no printer command (lp) available")
		}
		return exec.Command("lp", "-o", "media=A4", "-o", "fit-to-page", path).Run()
	}
}

func portableDir(exe string) (string, bool) {
	if exe == "" {
		return "", false
	}
	dir := filepath.Dir(exe)
	info, err := os.Stat(filepath.Join(dir, PortableMarker))
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return dir, true
}
