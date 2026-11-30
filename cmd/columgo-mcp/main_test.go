// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

// Typical case: a real database answers requests from a JSON-RPC stream and
// the tool catalogue is reachable through the stdio transport.
func TestRunServesRequests(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateLoft(store.LoftInput{Name: "Pombal"}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"lofts_list","arguments":{}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
	}, "\n") + "\n"
	var out, errOut bytes.Buffer
	if err := run([]string{"--db", db}, strings.NewReader(input), &out, &errOut); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("answers = %d, want 2 (%q)", len(lines), out.String())
	}
	for i, id := range []float64{1, 2} {
		var msg struct {
			ID float64 `json:"id"`
		}
		if err := json.Unmarshal([]byte(lines[i]), &msg); err != nil {
			t.Fatal(err)
		}
		if msg.ID != id {
			t.Fatalf("answer %d id = %v, want %v", i, msg.ID, id)
		}
	}
	if !strings.Contains(lines[1], "Pombal") {
		t.Fatalf("lofts answer = %q", lines[1])
	}
	if errOut.Len() != 0 {
		t.Fatalf("unexpected diagnostics: %q", errOut.String())
	}
}

// Limit case: a malformed stream still emits a parse error before the server
// stops. Invalid case: a missing database and an unknown flag are rejected
// before any tool is exposed, with the language chosen by --lang.
func TestRunRejectsBadInput(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	if err := run([]string{"--db", db}, strings.NewReader(`{`), &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("missing database was accepted")
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()

	var out, errOut bytes.Buffer
	runErr := run([]string{"--db", db, "--lang", "en"}, strings.NewReader(`{`), &out, &errOut)
	if runErr == nil {
		t.Fatal("malformed stream was accepted")
	}
	if !strings.Contains(out.String(), "-32700") {
		t.Fatalf("parse answer = %q", out.String())
	}
	if !strings.Contains(runErr.Error(), "MCP server stopped") {
		t.Fatalf("English failure = %q", runErr)
	}
	errOut.Reset()
	if err := run([]string{"--unknown"}, strings.NewReader(""), &bytes.Buffer{}, &errOut); err == nil {
		t.Fatal("unknown flag was accepted")
	}
}
