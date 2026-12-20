// SPDX-License-Identifier: MIT

package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/i18n"
)

var expectedTools = []string{
	ToolOverview, ToolLofts, ToolPigeons,
	ToolContactsList, ToolContactsAdd, ToolContactsUpdate, ToolContactsDelete,
	ToolFamilyTree, ToolPhotoImport, ToolDocumentsList,
	ToolDocumentPedigree, ToolDocumentFlyer, ToolPedigreeImage,
	ToolCOICalculator, ToolColorCalculator, ToolSaleLineGet, ToolSaleLineSet,
	ToolHealthList, ToolHealthAdd, ToolHealthDelete, ToolHealthCertificate, ToolNestCard,
	ToolProfileGet, ToolProfileSet, ToolLogoImport,
	ToolPigeonsAdd, ToolPigeonsUpdate, ToolPigeonsParents,
	ToolPigeonsImport, ToolPigeonsExport,
	ToolLoftsAdd, ToolLoftsUpdate, ToolLoftsDelete,
	ToolBreedingPairs, ToolBreedingPlan, ToolBreedingActivate,
	ToolBreedingClutches, ToolBreedingClutch, ToolBreedingOffspring,
	ToolBreedingFertility, ToolUIManifest, ToolUIAudit, ToolSelfTest,
	ToolBackupBundle, ToolRestoreBundle,
}

func envelope(method string, id any, params any) []byte {
	msg := map[string]any{"jsonrpc": "2.0", "method": method}
	if id != nil {
		msg["id"] = id
	}
	if params != nil {
		msg["params"] = params
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		panic(err)
	}
	return raw
}

func decodeResponse(t *testing.T, raw []byte) response {
	t.Helper()
	var resp response
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("response %q is not JSON: %v", raw, err)
	}
	return resp
}

func rpcErrorOf(t *testing.T, raw []byte) *rpcError {
	t.Helper()
	resp := decodeResponse(t, raw)
	if resp.Error == nil {
		t.Fatalf("expected an error response, got %q", raw)
	}
	return resp.Error
}

func callTool(t *testing.T, s *Server, name string, args map[string]any) callResult {
	t.Helper()
	params := map[string]any{"name": name}
	if args != nil {
		params["arguments"] = args
	}
	resp := decodeResponse(t, s.Handle(context.Background(), envelope("tools/call", 1, params)))
	if resp.Error != nil {
		t.Fatalf("call %s: %+v", name, resp.Error)
	}
	encoded, err := json.Marshal(resp.Result)
	if err != nil {
		t.Fatal(err)
	}
	var result callResult
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Content) != 1 || result.Content[0].Type != "text" {
		t.Fatalf("call %s content = %+v", name, result.Content)
	}
	return result
}

func resultText(t *testing.T, result callResult) json.RawMessage {
	t.Helper()
	if result.IsError {
		t.Fatalf("tool failed: %s", result.Content[0].Text)
	}
	return json.RawMessage(result.Content[0].Text)
}

func callToolFails(t *testing.T, s *Server, name string, args map[string]any) string {
	t.Helper()
	result := callTool(t, s, name, args)
	if !result.IsError {
		t.Fatalf("call %s unexpectedly succeeded: %s", name, result.Content[0].Text)
	}
	return result.Content[0].Text
}

func testServer(t *testing.T, lang string) *Server {
	t.Helper()
	return NewServer(filepath.Join(t.TempDir(), "data.sqlite"), "test", i18n.New(lang))
}

// Typical case: initialize, tool discovery and ping answer the standard
// methods with protocol data and translated descriptions.
func TestHandleInitializeToolsAndPing(t *testing.T) {
	pt := testServer(t, "pt-PT")
	resp := decodeResponse(t, pt.Handle(context.Background(), envelope("initialize", 1, nil)))
	encoded, _ := json.Marshal(resp.Result)
	var init initializeResult
	if err := json.Unmarshal(encoded, &init); err != nil {
		t.Fatal(err)
	}
	if init.ProtocolVersion != protocolVersion || init.ServerInfo.Name != "ColumGo" || init.ServerInfo.Version != "test" {
		t.Fatalf("initialize = %+v", init)
	}

	resp = decodeResponse(t, pt.Handle(context.Background(), envelope("tools/list", "list", nil)))
	encoded, _ = json.Marshal(resp.Result)
	var listing struct {
		Tools []Tool `json:"tools"`
	}
	if err := json.Unmarshal(encoded, &listing); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(listing.Tools))
	for _, tool := range listing.Tools {
		names = append(names, tool.Name)
	}
	if len(names) != len(expectedTools) {
		t.Fatalf("tools = %v, want %v", names, expectedTools)
	}
	for i, name := range expectedTools {
		if names[i] != name {
			t.Fatalf("tools = %v, want %v", names, expectedTools)
		}
	}
	for _, tool := range listing.Tools {
		if tool.Description == "" || strings.Contains(tool.Description, "mcp.tool.") {
			t.Fatalf("tool %s has an untranslated description: %q", tool.Name, tool.Description)
		}
		if tool.InputSchema.Type != "object" {
			t.Fatalf("tool %s schema = %+v", tool.Name, tool.InputSchema)
		}
	}
	for _, tool := range listing.Tools {
		if tool.Name == ToolContactsAdd {
			if len(tool.InputSchema.Required) != 1 || tool.InputSchema.Required[0] != "name" {
				t.Fatalf("contacts_add required = %v", tool.InputSchema.Required)
			}
			if tool.InputSchema.Properties["name"].Type != "string" {
				t.Fatalf("contacts_add name property = %+v", tool.InputSchema.Properties["name"])
			}
		}
	}

	en := testServer(t, "en")
	resp = decodeResponse(t, en.Handle(context.Background(), envelope("tools/list", 1, nil)))
	encoded, _ = json.Marshal(resp.Result)
	listing = struct {
		Tools []Tool `json:"tools"`
	}{}
	_ = json.Unmarshal(encoded, &listing)
	if !strings.Contains(listing.Tools[5].Description, "contact") {
		t.Fatalf("English description = %q", listing.Tools[5].Description)
	}
	resp = decodeResponse(t, pt.Handle(context.Background(), envelope("ping", 0, nil)))
	pingResult, _ := json.Marshal(resp.Result)
	if string(resp.ID) != "0" || string(pingResult) != "{}" {
		t.Fatalf("ping = %+v", resp)
	}
}

// Limit case: a batch answers only requests, notifications stay silent, and
// numeric and string identifiers are returned unchanged.
func TestHandleBatchAndNotifications(t *testing.T) {
	s := testServer(t, "pt-PT")
	batch := append([]byte{'['}, envelope("ping", 1, nil)...)
	batch = append(batch, ',')
	batch = append(batch, envelope("notifications/initialized", nil, nil)...)
	batch = append(batch, ',')
	batch = append(batch, envelope("ping", "abc", nil)...)
	batch = append(batch, ']')

	var answers []json.RawMessage
	if err := json.Unmarshal(s.Handle(context.Background(), batch), &answers); err != nil {
		t.Fatal(err)
	}
	if len(answers) != 2 {
		t.Fatalf("batch answers = %d, want 2", len(answers))
	}
	first, second := decodeResponse(t, answers[0]), decodeResponse(t, answers[1])
	if string(first.ID) != "1" || string(second.ID) != `"abc"` {
		t.Fatalf("batch ids = %s, %s", first.ID, second.ID)
	}
	if out := s.Handle(context.Background(), envelope("notifications/initialized", nil, nil)); out != nil {
		t.Fatalf("notification answered %q", out)
	}
	if out := s.Handle(context.Background(), nil); out != nil {
		t.Fatalf("empty input answered %q", out)
	}
}

// Invalid case: bad JSON-RPC framing, unknown methods and tools, and arguments
// that violate the declared schema are rejected with standard error codes.
func TestHandleInvalidRequests(t *testing.T) {
	pt := testServer(t, "pt-PT")
	cases := []struct {
		name string
		raw  []byte
		code int
		want string
	}{
		{"parse", []byte(`{`), codeParseError, "inválido"},
		{"version", []byte(`{"jsonrpc":"1.0","id":1,"method":"ping"}`), codeInvalidRequest, "inválido"},
		{"method", envelope("unknown", 1, nil), codeMethodNotFound, "método desconhecido"},
		{"params", envelope("tools/call", 1, nil), codeInvalidParams, "parâmetros"},
		{"tool", envelope("tools/call", 1, map[string]any{"name": "missing"}), codeInvalidParams, "ferramenta desconhecida"},
		{"required", envelope("tools/call", 1, map[string]any{
			"name": ToolContactsAdd, "arguments": map[string]any{},
		}), codeInvalidParams, "name"},
		{"type", envelope("tools/call", 1, map[string]any{
			"name": ToolFamilyTree, "arguments": map[string]any{"ring": "x", "generations": "3"},
		}), codeInvalidParams, "integer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := rpcErrorOf(t, pt.Handle(context.Background(), tc.raw))
			if err.Code != tc.code || !strings.Contains(err.Message, tc.want) {
				t.Fatalf("error = %+v, want code %d and %q", err, tc.code, tc.want)
			}
		})
	}
	en := testServer(t, "en")
	err := rpcErrorOf(t, en.Handle(context.Background(), envelope("tools/call", 1, map[string]any{"name": "missing"})))
	if !strings.Contains(err.Message, "unknown tool") {
		t.Fatalf("English error = %q", err.Message)
	}
}

// Typical and invalid case: the stdio transport reads a stream of JSON values,
// answers each request on its own line and reports malformed input.
func TestServeStream(t *testing.T) {
	s := testServer(t, "pt-PT")
	input := string(envelope("ping", 1, nil)) + "\n" + string(envelope("initialize", 2, nil)) + "\n"
	var out bytes.Buffer
	if err := Serve(context.Background(), strings.NewReader(input), &out, s); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d, want 2", len(lines))
	}
	for i, want := range []string{"1", "2"} {
		if id := string(decodeResponse(t, []byte(lines[i])).ID); id != want {
			t.Fatalf("line %d id = %q, want %q", i, id, want)
		}
	}

	out.Reset()
	if err := Serve(context.Background(), strings.NewReader(`{`), &out, s); err == nil {
		t.Fatal("malformed stream was accepted")
	}
	if err := rpcErrorOf(t, bytes.TrimSpace(out.Bytes())); err.Code != codeParseError {
		t.Fatalf("parse error = %+v", err)
	}
}
