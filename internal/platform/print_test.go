// SPDX-License-Identifier: MIT

package platform

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestPrintWindowsUsesPowerShellPrintVerb(t *testing.T) {
	path := `C:\Users\Demo\ColumGoData\exports\pedigree with spaces.pdf`
	var gotEnv []string
	var gotName string
	var gotArgs []string
	run := func(env []string, name string, args ...string) ([]byte, error) {
		gotEnv, gotName, gotArgs = env, name, args
		return nil, nil
	}
	if err := printWith("windows", path, nil, run); err != nil {
		t.Fatalf("printWith windows failed: %v", err)
	}
	if gotName != "powershell" {
		t.Fatalf("command = %q, want powershell", gotName)
	}
	args := strings.Join(gotArgs, " ")
	if !strings.Contains(args, "Start-Process") || !strings.Contains(args, "-Verb Print") ||
		!strings.Contains(args, "-WindowStyle Hidden") {
		t.Fatalf("unexpected PowerShell arguments: %v", gotArgs)
	}
	if len(gotEnv) != 1 || gotEnv[0] != "COLUMGO_PRINT_FILE="+path {
		t.Fatalf("environment = %v, want print file %q", gotEnv, path)
	}
}

func TestPrintUnixUsesLpA4(t *testing.T) {
	path := "/tmp/ColumGoData/exports/pedigree.pdf"
	looked := ""
	lookPath := func(name string) (string, error) {
		looked = name
		return "/usr/bin/" + name, nil
	}
	var gotName string
	var gotArgs []string
	run := func(_ []string, name string, args ...string) ([]byte, error) {
		gotName, gotArgs = name, args
		return nil, nil
	}
	if err := printWith("linux", path, lookPath, run); err != nil {
		t.Fatalf("printWith linux failed: %v", err)
	}
	if looked != "lp" || gotName != "lp" {
		t.Fatalf("lookPath=%q command=%q, want lp", looked, gotName)
	}
	wantArgs := []string{"-o", "media=A4", "-o", "fit-to-page", path}
	if strings.Join(gotArgs, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("lp args = %v, want %v", gotArgs, wantArgs)
	}
}

func TestPrintFailures(t *testing.T) {
	path := "/tmp/pedigree.pdf"
	notFound := func(string) (string, error) { return "", exec.ErrNotFound }
	okLookPath := func(name string) (string, error) { return "/usr/bin/" + name, nil }
	called := false
	failRun := func(out string, err error) printRunner {
		return func(_ []string, _ string, _ ...string) ([]byte, error) {
			called = true
			return []byte(out), err
		}
	}

	cases := []struct {
		name    string
		goos    string
		path    string
		look    func(string) (string, error)
		run     printRunner
		wantErr string
	}{
		{
			name:    "windows print verb rejected",
			goos:    "windows",
			path:    `C:\data\pedigree.pdf`,
			run:     failRun("The specified verb is not supported.", errors.New("exit status 1")),
			wantErr: "The specified verb is not supported.",
		},
		{
			name:    "linux no default printer",
			goos:    "linux",
			path:    path,
			look:    okLookPath,
			run:     failRun("lp: Error - no default destination available.\n", errors.New("exit status 1")),
			wantErr: "no default destination",
		},
		{
			name:    "linux missing lp",
			goos:    "linux",
			path:    path,
			look:    notFound,
			wantErr: "no printer command",
		},
		{
			name:    "empty path",
			goos:    "linux",
			path:    "   ",
			look:    okLookPath,
			wantErr: "empty document path",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called = false
			err := printWith(tc.goos, tc.path, tc.look, tc.run)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want substring %q", err, tc.wantErr)
			}
			if tc.name != "empty path" && tc.name != "linux missing lp" && !called {
				t.Fatal("printer command was not called")
			}
			if tc.name != "empty path" && tc.name != "linux missing lp" {
				if !strings.Contains(err.Error(), tc.path) {
					t.Fatalf("error = %v, want document path %q", err, tc.path)
				}
			}
		})
	}
}
