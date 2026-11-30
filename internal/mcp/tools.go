// SPDX-License-Identifier: MIT

package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// Tool names are protocol identifiers, stable for clients and independent of
// the interface language.
const (
	ToolOverview         = "overview"
	ToolLofts            = "lofts_list"
	ToolPigeons          = "pigeons_list"
	ToolSamples          = "samples_load"
	ToolContactsList     = "contacts_list"
	ToolContactsAdd      = "contacts_add"
	ToolContactsUpdate   = "contacts_update"
	ToolContactsDelete   = "contacts_delete"
	ToolFamilyTree       = "family_tree"
	ToolPhotoImport      = "photo_import"
	ToolDocumentsList    = "documents_list"
	ToolDocumentPedigree = "document_pedigree"
	ToolDocumentFlyer    = "document_flyer"
)

func objectSchema(props map[string]string, required ...string) Schema {
	s := Schema{Type: "object", Properties: map[string]Property{}, Required: required}
	for name, kind := range props {
		s.Properties[name] = Property{Type: kind}
	}
	return s
}

// registerTools is the explicit catalogue of the MCP surface. Every entry
// names one service operation; there is no reflection or hidden fallback.
func (s *Server) registerTools() {
	defs := []struct {
		name        string
		description string
		schema      Schema
		handler     Handler
	}{
		{
			ToolOverview, s.cat.T("mcp.tool.overview"),
			objectSchema(nil),
			s.toolOverview,
		},
		{
			ToolLofts, s.cat.T("mcp.tool.lofts"),
			objectSchema(nil),
			s.toolLofts,
		},
		{
			ToolPigeons, s.cat.T("mcp.tool.pigeons"),
			objectSchema(map[string]string{"query": "string"}),
			s.toolPigeons,
		},
		{
			ToolSamples, s.cat.T("mcp.tool.samples"),
			objectSchema(nil),
			s.toolSamples,
		},
		{
			ToolContactsList, s.cat.T("mcp.tool.contacts.list"),
			objectSchema(nil),
			s.toolContactsList,
		},
		{
			ToolContactsAdd, s.cat.T("mcp.tool.contacts.add"),
			objectSchema(contactProps(), "name"),
			s.toolContactsAdd,
		},
		{
			ToolContactsUpdate, s.cat.T("mcp.tool.contacts.update"),
			objectSchema(contactProps(), "id", "name"),
			s.toolContactsUpdate,
		},
		{
			ToolContactsDelete, s.cat.T("mcp.tool.contacts.delete"),
			objectSchema(map[string]string{"id": "string"}, "id"),
			s.toolContactsDelete,
		},
		{
			ToolFamilyTree, s.cat.T("mcp.tool.family.tree"),
			objectSchema(map[string]string{
				"ring": "string", "direction": "string", "generations": "integer",
			}, "ring"),
			s.toolFamilyTree,
		},
		{
			ToolPhotoImport, s.cat.T("mcp.tool.photo.import"),
			objectSchema(map[string]string{
				"ring": "string", "name": "string", "data_base64": "string",
			}, "ring", "name", "data_base64"),
			s.toolPhotoImport,
		},
		{
			ToolDocumentsList, s.cat.T("mcp.tool.documents.list"),
			objectSchema(map[string]string{"ring": "string"}),
			s.toolDocumentsList,
		},
		{
			ToolDocumentPedigree, s.cat.T("mcp.tool.document.pedigree"),
			objectSchema(map[string]string{
				"ring": "string", "template": "string",
				"generations": "integer", "title": "string",
			}, "ring"),
			s.toolDocumentPedigree,
		},
		{
			ToolDocumentFlyer, s.cat.T("mcp.tool.document.flyer"),
			objectSchema(map[string]string{"ring": "string", "template": "string"}, "ring"),
			s.toolDocumentFlyer,
		},
	}
	for _, def := range defs {
		if err := s.tools.Register(Tool{
			Name: def.name, Description: def.description,
			InputSchema: def.schema, Handler: def.handler,
		}); err != nil {
			panic(err)
		}
	}
}

func contactProps() map[string]string {
	return map[string]string{
		"name": "string", "entity": "string", "entity_id": "string",
		"role": "string", "phone": "string", "email": "string",
		"address": "string", "notes": "string",
	}
}

func argsOf(raw json.RawMessage) map[string]any {
	args := map[string]any{}
	_ = json.Unmarshal(raw, &args)
	return args
}

func argString(args map[string]any, key string) string {
	value, _ := args[key].(string)
	return strings.TrimSpace(value)
}

func argInt(args map[string]any, key string) int {
	value, _ := args[key].(float64)
	return int(value)
}

func contactInput(args map[string]any) store.ContactInput {
	return store.ContactInput{
		Name: argString(args, "name"), Entity: argString(args, "entity"),
		EntityID: argString(args, "entity_id"), Role: argString(args, "role"),
		Phone: argString(args, "phone"), Email: argString(args, "email"),
		Address: argString(args, "address"), Notes: argString(args, "notes"),
	}
}

func (s *Server) toolOverview(context.Context, json.RawMessage) (any, error) {
	return service.Overview(s.dbPath)
}

func (s *Server) toolLofts(context.Context, json.RawMessage) (any, error) {
	return service.Lofts(s.dbPath)
}

func (s *Server) toolPigeons(_ context.Context, raw json.RawMessage) (any, error) {
	return service.Pigeons(s.dbPath, argString(argsOf(raw), "query"))
}

func (s *Server) toolSamples(context.Context, json.RawMessage) (any, error) {
	data, err := service.SeedDemo(s.dbPath)
	if err != nil {
		return nil, err
	}
	loft := ""
	if data.Loft != nil {
		loft = data.Loft.Name
	}
	return struct {
		Loft     string `json:"loft"`
		Pigeons  int    `json:"pigeons"`
		Contacts int    `json:"contacts"`
	}{loft, len(data.Pigeons), len(data.Contacts)}, nil
}

func (s *Server) toolContactsList(context.Context, json.RawMessage) (any, error) {
	return service.Contacts(s.dbPath)
}

func (s *Server) toolContactsAdd(_ context.Context, raw json.RawMessage) (any, error) {
	return service.AddContact(s.dbPath, contactInput(argsOf(raw)))
}

func (s *Server) toolContactsUpdate(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	id := argString(args, "id")
	if err := service.UpdateContact(s.dbPath, id, contactInput(args)); err != nil {
		return nil, err
	}
	return struct {
		ID      string `json:"id"`
		Updated bool   `json:"updated"`
	}{id, true}, nil
}

func (s *Server) toolContactsDelete(_ context.Context, raw json.RawMessage) (any, error) {
	id := argString(argsOf(raw), "id")
	if err := service.DeleteContact(s.dbPath, id); err != nil {
		return nil, err
	}
	return struct {
		ID      string `json:"id"`
		Deleted bool   `json:"deleted"`
	}{id, true}, nil
}

func (s *Server) toolFamilyTree(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	direction := argString(args, "direction")
	if direction == "" {
		direction = service.TreeAscending
	}
	generations := argInt(args, "generations")
	if generations == 0 {
		generations = store.DefaultTreeGenerations
	}
	return service.FamilyTree(s.dbPath, argString(args, "ring"), direction, generations)
}

func (s *Server) toolPhotoImport(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	name := argString(args, "name")
	data, err := base64.StdEncoding.DecodeString(argString(args, "data_base64"))
	if err != nil {
		return nil, &store.Error{Key: store.KeyPhotoNotImage, Value: name}
	}
	result, err := service.ImportPigeonPhoto(s.dbPath, argString(args, "ring"), name, data)
	if err != nil {
		return nil, err
	}
	return struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Width       int    `json:"width"`
		Height      int    `json:"height"`
		InputBytes  int    `json:"input_bytes"`
		OutputBytes int    `json:"output_bytes"`
	}{result.Attachment.ID, result.Attachment.OriginalName, result.Width,
		result.Height, result.InputBytes, result.OutputBytes}, nil
}

func (s *Server) toolDocumentsList(_ context.Context, raw json.RawMessage) (any, error) {
	return service.Documents(s.dbPath, argString(argsOf(raw), "ring"))
}

func (s *Server) toolDocumentPedigree(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	result, err := service.PedigreeDocument(s.dbPath, argString(args, "ring"),
		argString(args, "template"), strings.ToUpper(s.cat.T("pedigree.title")),
		argInt(args, "generations"))
	if err != nil {
		return nil, err
	}
	return documentResultFor(result), nil
}

func (s *Server) toolDocumentFlyer(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	labels := service.FlyerLabels{
		Title: s.cat.T("flyer.title"), Contacts: s.cat.T("flyer.contacts"),
	}
	result, err := service.FlyerDocument(s.dbPath, argString(args, "ring"),
		argString(args, "template"), labels)
	if err != nil {
		return nil, err
	}
	return documentResultFor(result), nil
}

type documentResult struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Template string `json:"template"`
	EntityID string `json:"entity_id"`
	Path     string `json:"path"`
	SHA256   string `json:"sha256"`
	Bytes    int    `json:"bytes"`
}

func documentResultFor(result *service.GeneratedDocument) documentResult {
	return documentResult{
		ID: result.Record.ID, Kind: result.Record.Kind,
		Template: result.Record.TemplateID, EntityID: result.Record.EntityID,
		Path: result.Record.Path, SHA256: result.Record.SHA256, Bytes: result.Bytes,
	}
}
