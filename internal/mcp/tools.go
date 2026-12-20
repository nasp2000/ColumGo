// SPDX-License-Identifier: MIT

package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"github.com/nasp2000/columgo/internal/core/coi"
	"github.com/nasp2000/columgo/internal/core/genetics"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/nav"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// Tool names are protocol identifiers, stable for clients and independent of
// the interface language.
const (
	ToolOverview          = "overview"
	ToolLofts             = "lofts_list"
	ToolPigeons           = "pigeons_list"
	ToolContactsList      = "contacts_list"
	ToolContactsAdd       = "contacts_add"
	ToolContactsUpdate    = "contacts_update"
	ToolContactsDelete    = "contacts_delete"
	ToolFamilyTree        = "family_tree"
	ToolPhotoImport       = "photo_import"
	ToolDocumentsList     = "documents_list"
	ToolDocumentPedigree  = "document_pedigree"
	ToolDocumentFlyer     = "document_flyer"
	ToolPedigreeImage     = "pedigree_image"
	ToolCOICalculator     = "coi_calculator"
	ToolColorCalculator   = "colour_calculator"
	ToolSaleLineGet       = "sale_line_get"
	ToolSaleLineSet       = "sale_line_set"
	ToolHealthList        = "health_list"
	ToolHealthAdd         = "health_add"
	ToolHealthDelete      = "health_delete"
	ToolHealthCertificate = "health_certificate"
	ToolNestCard          = "nest_card"
	ToolProfileGet        = "loft_profile_get"
	ToolProfileSet        = "loft_profile_set"
	ToolLogoImport        = "loft_logo_import"

	ToolPigeonsAdd        = "pigeons_add"
	ToolPigeonsUpdate     = "pigeons_update"
	ToolPigeonsParents    = "pigeons_parents"
	ToolPigeonsImport     = "pigeons_import_csv"
	ToolPigeonsExport     = "pigeons_export_csv"
	ToolLoftsAdd          = "lofts_add"
	ToolLoftsUpdate       = "lofts_update"
	ToolLoftsDelete       = "lofts_delete"
	ToolBreedingPairs     = "breeding_pairs"
	ToolBreedingPlan      = "breeding_plan"
	ToolBreedingActivate  = "breeding_activate"
	ToolBreedingClutches  = "breeding_clutches"
	ToolBreedingClutch    = "breeding_record_clutch"
	ToolUIManifest        = "ui_manifest"
	ToolUIAudit           = "ui_audit"
	ToolSelfTest          = "self_test"
	ToolBreedingOffspring = "breeding_register_offspring"
	ToolBreedingFertility = "breeding_fertility"
	ToolBackupBundle      = "backup_bundle"
	ToolRestoreBundle     = "restore_bundle"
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
			objectSchema(map[string]string{
				"ring": "string", "template": "string",
				"generations": "integer", "contacts": "array",
			}, "ring"),
			s.toolDocumentFlyer,
		},
		{
			ToolPedigreeImage, s.cat.T("mcp.tool.pedigree.image"),
			objectSchema(map[string]string{
				"ring": "string", "template": "string", "generations": "integer",
			}, "ring"),
			s.toolPedigreeImage,
		},
		{
			ToolCOICalculator, s.cat.T("mcp.tool.coi.calculator"),
			objectSchema(map[string]string{"male": "object", "female": "object"}, "male", "female"),
			s.toolCOICalculator,
		},
		{
			ToolColorCalculator, s.cat.T("mcp.tool.colour.calculator"),
			objectSchema(map[string]string{"male": "object", "female": "object"}, "male", "female"),
			s.toolColorCalculator,
		},
		{
			ToolSaleLineGet, s.cat.T("mcp.tool.sale.line.get"),
			objectSchema(nil),
			s.toolSaleLineGet,
		},
		{
			ToolSaleLineSet, s.cat.T("mcp.tool.sale.line.set"),
			objectSchema(map[string]string{"line": "string"}, "line"),
			s.toolSaleLineSet,
		},
		{ToolHealthList, s.cat.T("mcp.tool.health.list"), objectSchema(map[string]string{"ring": "string"}), s.toolHealthList},
		{ToolHealthAdd, s.cat.T("mcp.tool.health.add"), objectSchema(map[string]string{
			"ring": "string", "kind": "string", "date": "string", "product": "string", "procedure": "string",
			"dose": "string", "unit": "string", "vet": "string", "booster_date": "string", "notes": "string",
		}, "ring", "kind", "date"), s.toolHealthAdd},
		{ToolHealthDelete, s.cat.T("mcp.tool.health.delete"), objectSchema(map[string]string{"id": "string"}, "id"), s.toolHealthDelete},
		{ToolHealthCertificate, s.cat.T("mcp.tool.health.certificate"), objectSchema(nil), s.toolHealthCertificate},
		{ToolNestCard, s.cat.T("mcp.tool.nest.card"), objectSchema(map[string]string{"pair_id": "string"}, "pair_id"), s.toolNestCard},
		{ToolProfileGet, s.cat.T("mcp.tool.profile.get"), objectSchema(nil), s.toolProfileGet},
		{ToolProfileSet, s.cat.T("mcp.tool.profile.set"), objectSchema(map[string]string{"name": "string", "contacts": "string"}), s.toolProfileSet},
		{ToolLogoImport, s.cat.T("mcp.tool.logo.import"), objectSchema(map[string]string{"name": "string", "data_base64": "string"}, "data_base64"), s.toolLogoImport},
		{
			ToolPigeonsAdd, s.cat.T("mcp.tool.pigeons.add"),
			objectSchema(pigeonProps(), "ring"), s.toolPigeonsAdd,
		},
		{
			ToolPigeonsUpdate, s.cat.T("mcp.tool.pigeons.update"),
			objectSchema(pigeonProps(), "ring"), s.toolPigeonsUpdate,
		},
		{
			ToolPigeonsParents, s.cat.T("mcp.tool.pigeons.parents"),
			objectSchema(map[string]string{"ring": "string", "sire_ring": "string", "dam_ring": "string"}, "ring"),
			s.toolPigeonsParents,
		},
		{
			ToolPigeonsImport, s.cat.T("mcp.tool.pigeons.import"),
			objectSchema(map[string]string{"data_base64": "string"}, "data_base64"),
			s.toolPigeonsImport,
		},
		{
			ToolPigeonsExport, s.cat.T("mcp.tool.pigeons.export"),
			objectSchema(nil), s.toolPigeonsExport,
		},
		{
			ToolLoftsAdd, s.cat.T("mcp.tool.lofts.add"),
			objectSchema(loftProps(), "name"), s.toolLoftsAdd,
		},
		{
			ToolLoftsUpdate, s.cat.T("mcp.tool.lofts.update"),
			objectSchema(loftProps(), "id", "name"), s.toolLoftsUpdate,
		},
		{
			ToolLoftsDelete, s.cat.T("mcp.tool.lofts.delete"),
			objectSchema(map[string]string{"id": "string"}, "id"), s.toolLoftsDelete,
		},
		{
			ToolBreedingPairs, s.cat.T("mcp.tool.breeding.pairs"),
			objectSchema(nil), s.toolBreedingPairs,
		},
		{
			ToolBreedingPlan, s.cat.T("mcp.tool.breeding.plan"),
			objectSchema(map[string]string{
				"season": "string", "cock_id": "string", "hen_id": "string",
			}, "cock_id", "hen_id"), s.toolBreedingPlan,
		},
		{
			ToolBreedingActivate, s.cat.T("mcp.tool.breeding.activate"),
			objectSchema(map[string]string{"id": "string", "nest": "string", "start_date": "string"}, "id"),
			s.toolBreedingActivate,
		},
		{
			ToolBreedingClutches, s.cat.T("mcp.tool.breeding.clutches"),
			objectSchema(map[string]string{"pair_id": "string"}, "pair_id"),
			s.toolBreedingClutches,
		},
		{
			ToolBreedingClutch, s.cat.T("mcp.tool.breeding.record.clutch"),
			objectSchema(map[string]string{
				"pair_id": "string", "eggs": "integer", "lay_date": "string", "notes": "string",
			}, "pair_id"), s.toolBreedingClutch,
		},
		{
			ToolBreedingOffspring, s.cat.T("mcp.tool.breeding.offspring"),
			objectSchema(map[string]string{
				"clutch_id": "string", "hatch_date": "string", "rings": "array",
			}, "clutch_id", "rings"), s.toolBreedingOffspring,
		},
		{
			ToolBreedingFertility, s.cat.T("mcp.tool.breeding.fertility"),
			objectSchema(map[string]string{"season_id": "string"}), s.toolBreedingFertility,
		},
		{
			ToolUIManifest, s.cat.T("mcp.tool.ui.manifest"),
			objectSchema(nil), s.toolUIManifest,
		},
		{
			ToolUIAudit, s.cat.T("mcp.tool.ui.audit"),
			objectSchema(nil), s.toolUIAudit,
		},
		{
			ToolSelfTest, s.cat.T("mcp.tool.selftest"),
			objectSchema(nil), s.toolSelfTest,
		},
		{
			ToolBackupBundle, s.cat.T("mcp.tool.backup"),
			objectSchema(map[string]string{"target": "string"}, "target"), s.toolBackupBundle,
		},
		{
			ToolRestoreBundle, s.cat.T("mcp.tool.restore"),
			objectSchema(map[string]string{"archive": "string"}, "archive"), s.toolRestoreBundle,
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

func pigeonProps() map[string]string {
	return map[string]string{
		"ring": "string", "name": "string", "sex": "string", "loft_id": "string",
		"sire_id": "string", "dam_id": "string",
		"sire_origin": "string", "dam_origin": "string", "birth_date": "string",
		"colour": "string", "pattern": "string", "strain": "string", "notes": "string",
	}
}

func loftProps() map[string]string {
	return map[string]string{
		"id": "string", "name": "string", "owner": "string", "address": "string",
		"country": "string", "phone": "string", "email": "string", "notes": "string",
	}
}

func pigeonInput(args map[string]any) store.PigeonInput {
	return store.PigeonInput{
		LoftID: argString(args, "loft_id"), Ring: argString(args, "ring"),
		Name: argString(args, "name"), Sex: argString(args, "sex"),
		SireID: argString(args, "sire_id"), DamID: argString(args, "dam_id"),
		SireOrigin: argString(args, "sire_origin"), DamOrigin: argString(args, "dam_origin"),
		BirthDate: argString(args, "birth_date"), Colour: argString(args, "colour"),
		Pattern: argString(args, "pattern"), Strain: argString(args, "strain"),
		Notes: argString(args, "notes"),
	}
}

func loftInput(args map[string]any) store.LoftInput {
	return store.LoftInput{
		Name: argString(args, "name"), Owner: argString(args, "owner"),
		Address: argString(args, "address"), Country: argString(args, "country"),
		Phone: argString(args, "phone"), Email: argString(args, "email"),
		Notes: argString(args, "notes"),
	}
}

func argStrings(args map[string]any, key string) []string {
	values, _ := args[key].([]any)
	out := make([]string, 0, len(values))
	for _, value := range values {
		if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
			out = append(out, strings.TrimSpace(text))
		}
	}
	return out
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

func (s *Server) toolPigeonsAdd(_ context.Context, raw json.RawMessage) (any, error) {
	return service.AddPigeon(s.dbPath, pigeonInput(argsOf(raw)))
}

func (s *Server) toolPigeonsUpdate(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	bird, err := service.GetPigeon(s.dbPath, argString(args, "ring"))
	if err != nil {
		return nil, err
	}
	in := pigeonInput(args)
	if in.LoftID != "" {
		bird.LoftID = in.LoftID
	}
	bird.Name, bird.Sex = in.Name, in.Sex
	bird.BirthDate, bird.Colour = in.BirthDate, in.Colour
	bird.Pattern, bird.Strain, bird.Notes = in.Pattern, in.Strain, in.Notes
	if _, ok := args["sire_id"]; ok {
		bird.SireID = in.SireID
		if bird.SireID != "" {
			bird.SireOrigin = ""
		}
	}
	if _, ok := args["sire_origin"]; ok {
		bird.SireOrigin = in.SireOrigin
		if bird.SireOrigin != "" {
			bird.SireID = ""
		}
	}
	if _, ok := args["dam_id"]; ok {
		bird.DamID = in.DamID
		if bird.DamID != "" {
			bird.DamOrigin = ""
		}
	}
	if _, ok := args["dam_origin"]; ok {
		bird.DamOrigin = in.DamOrigin
		if bird.DamOrigin != "" {
			bird.DamID = ""
		}
	}
	saved, err := service.UpdatePigeon(s.dbPath, *bird)
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func (s *Server) toolPigeonsParents(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	ring := argString(args, "ring")
	if err := service.SetPigeonParents(s.dbPath, ring,
		argString(args, "sire_ring"), argString(args, "dam_ring")); err != nil {
		return nil, err
	}
	return struct {
		Ring string `json:"ring"`
		Done bool   `json:"done"`
	}{ring, true}, nil
}

func (s *Server) toolPigeonsImport(_ context.Context, raw json.RawMessage) (any, error) {
	data, err := base64.StdEncoding.DecodeString(argString(argsOf(raw), "data_base64"))
	if err != nil {
		return nil, err
	}
	return service.ImportPigeons(s.dbPath, data)
}

func (s *Server) toolPigeonsExport(context.Context, json.RawMessage) (any, error) {
	data, err := service.ExportPigeons(s.dbPath)
	if err != nil {
		return nil, err
	}
	return struct {
		DataBase64 string `json:"data_base64"`
		Bytes      int    `json:"bytes"`
	}{base64.StdEncoding.EncodeToString(data), len(data)}, nil
}

func (s *Server) toolLoftsAdd(_ context.Context, raw json.RawMessage) (any, error) {
	return service.AddLoft(s.dbPath, loftInput(argsOf(raw)))
}

func (s *Server) toolLoftsUpdate(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	id := argString(args, "id")
	if err := service.UpdateLoft(s.dbPath, id, loftInput(args)); err != nil {
		return nil, err
	}
	return struct {
		ID      string `json:"id"`
		Updated bool   `json:"updated"`
	}{id, true}, nil
}

func (s *Server) toolLoftsDelete(_ context.Context, raw json.RawMessage) (any, error) {
	id := argString(argsOf(raw), "id")
	if err := service.DeleteLoft(s.dbPath, id); err != nil {
		return nil, err
	}
	return struct {
		ID      string `json:"id"`
		Deleted bool   `json:"deleted"`
	}{id, true}, nil
}

func (s *Server) toolBreedingPairs(context.Context, json.RawMessage) (any, error) {
	return service.BreedingPairs(s.dbPath)
}

func (s *Server) toolBreedingPlan(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	return service.PlanBreedingPair(s.dbPath, argString(args, "season"),
		argString(args, "cock_id"), argString(args, "hen_id"))
}

func (s *Server) toolBreedingActivate(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	id := argString(args, "id")
	if err := service.ActivateBreedingPair(s.dbPath, id,
		argString(args, "nest"), argString(args, "start_date")); err != nil {
		return nil, err
	}
	return struct {
		ID        string `json:"id"`
		Activated bool   `json:"activated"`
	}{id, true}, nil
}

func (s *Server) toolBreedingClutches(_ context.Context, raw json.RawMessage) (any, error) {
	return service.Clutches(s.dbPath, argString(argsOf(raw), "pair_id"))
}

func (s *Server) toolBreedingClutch(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	return service.RecordClutch(s.dbPath, argString(args, "pair_id"),
		argInt(args, "eggs"), argString(args, "lay_date"), argString(args, "notes"))
}

func (s *Server) toolBreedingOffspring(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	return service.RegisterOffspring(s.dbPath, argString(args, "clutch_id"),
		argString(args, "hatch_date"), argStrings(args, "rings"))
}

func (s *Server) toolBreedingFertility(_ context.Context, raw json.RawMessage) (any, error) {
	return service.FertilityReport(s.dbPath, argString(argsOf(raw), "season_id"))
}

type menuItemView struct {
	Action    string `json:"action,omitempty"`
	Label     string `json:"label,omitempty"`
	LabelKey  string `json:"label_key,omitempty"`
	Separator bool   `json:"separator,omitempty"`
	Checked   bool   `json:"checked,omitempty"`
}

type menuGroupView struct {
	Label string         `json:"label"`
	Key   string         `json:"label_key"`
	Items []menuItemView `json:"items"`
}

func (s *Server) toolUIManifest(context.Context, json.RawMessage) (any, error) {
	groups := make([]menuGroupView, 0)
	for _, group := range nav.Menus() {
		view := menuGroupView{Label: s.cat.T(group.LabelKey), Key: group.LabelKey}
		for _, item := range group.Items {
			entry := menuItemView{
				Action: string(item.Action), LabelKey: item.LabelKey,
				Separator: item.Separator, Checked: item.Checked,
			}
			if item.LabelKey != "" {
				entry.Label = s.cat.T(item.LabelKey)
			}
			view.Items = append(view.Items, entry)
		}
		groups = append(groups, view)
	}
	tabs := make([]map[string]string, 0)
	for _, tab := range nav.Tabs() {
		tabs = append(tabs, map[string]string{
			"key": tab.Key, "label": s.cat.T(tab.LabelKey), "label_key": tab.LabelKey,
		})
	}
	cards := make([]map[string]string, 0)
	for _, card := range nav.Cards() {
		cards = append(cards, map[string]string{
			"key": card.Key, "label": s.cat.T(card.LabelKey),
			"label_key": card.LabelKey, "tab": card.Tab,
		})
	}
	return struct {
		Menus []menuGroupView     `json:"menus"`
		Tabs  []map[string]string `json:"tabs"`
		Cards []map[string]string `json:"cards"`
	}{groups, tabs, cards}, nil
}

// toolUIAudit checks the catalogue used by the window against the translation
// catalogue, so the assistant can verify every menu/tab/card option exists.
func auditNavigation(cat *i18n.Catalog) []string {
	var issues []string
	check := func(key string) {
		if key == "" || cat.T(key) == key {
			issues = append(issues, "missing translation: "+key)
		}
	}
	for _, group := range nav.Menus() {
		check(group.LabelKey)
		if len(group.Items) == 0 {
			issues = append(issues, "empty menu: "+group.LabelKey)
		}
		for _, item := range group.Items {
			if item.Separator {
				continue
			}
			if item.Action == "" {
				issues = append(issues, "menu item without action: "+item.LabelKey)
			}
			check(item.LabelKey)
		}
	}
	tabs := map[string]bool{}
	for _, tab := range nav.Tabs() {
		tabs[tab.Key] = true
		check(tab.LabelKey)
	}
	for _, card := range nav.Cards() {
		check(card.LabelKey)
		if !tabs[card.Tab] {
			issues = append(issues, "card points to unknown tab: "+card.Key)
		}
	}
	return issues
}

func (s *Server) toolUIAudit(context.Context, json.RawMessage) (any, error) {
	issues := auditNavigation(s.cat)
	return struct {
		OK      bool     `json:"ok"`
		Issues  []string `json:"issues"`
		Actions int      `json:"actions"`
		Menus   int      `json:"menus"`
		Tabs    int      `json:"tabs"`
		Cards   int      `json:"cards"`
	}{len(issues) == 0, issues, len(nav.Actions()), len(nav.Menus()), len(nav.Tabs()), len(nav.Cards())}, nil
}

func (s *Server) toolBackupBundle(_ context.Context, raw json.RawMessage) (any, error) {
	target := argString(argsOf(raw), "target")
	if err := service.BackupBundle(s.dbPath, target); err != nil {
		return nil, err
	}
	return struct {
		Target string `json:"target"`
		Done   bool   `json:"done"`
	}{target, true}, nil
}

func (s *Server) toolRestoreBundle(_ context.Context, raw json.RawMessage) (any, error) {
	archive := argString(argsOf(raw), "archive")
	if err := service.RestoreBundle(archive, s.dbPath); err != nil {
		return nil, err
	}
	return struct {
		Archive string `json:"archive"`
		Done    bool   `json:"done"`
	}{archive, true}, nil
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
	result, err := service.PedigreeDocumentWithLabels(s.dbPath, argString(args, "ring"),
		argString(args, "template"), strings.ToUpper(s.cat.T("pedigree.title")),
		argInt(args, "generations"), service.PedigreeLabels{
			Owner: s.cat.T("pigeons.loft.owner"), Loft: s.cat.T("pigeons.field.loft"),
		})
	if err != nil {
		return nil, err
	}
	return documentResultFor(result), nil
}

func (s *Server) toolDocumentFlyer(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	labels := service.FlyerLabels{
		Title: s.cat.T("flyer.title"), Contacts: s.cat.T("flyer.contacts"),
		Owner: s.cat.T("pigeons.loft.owner"), Loft: s.cat.T("pigeons.field.loft"),
	}
	result, err := service.FlyerDocumentWithOptions(s.dbPath, argString(args, "ring"),
		argString(args, "template"), labels, argInt(args, "generations"), argStrings(args, "contacts"))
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

func (s *Server) toolPedigreeImage(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	data, err := service.PedigreePNG(s.dbPath, argString(args, "ring"), argString(args, "template"),
		s.cat.T("pedigree.title"), argInt(args, "generations"), service.PedigreeLabels{
			Owner: s.cat.T("pigeons.loft.owner"), Loft: s.cat.T("pigeons.field.loft"),
		})
	if err != nil {
		return nil, err
	}
	return struct {
		Bytes     int    `json:"bytes"`
		PNGBase64 string `json:"png_base64"`
	}{len(data), base64.StdEncoding.EncodeToString(data)}, nil
}

func objectOf(args map[string]any, key string) map[string]any {
	value, _ := args[key].(map[string]any)
	if value == nil {
		return map[string]any{}
	}
	return value
}

func (s *Server) toolCOICalculator(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	side := func(obj map[string]any) coi.CalculatorSide {
		return coi.CalculatorSide{
			Self: argString(obj, "self"), Sire: argString(obj, "sire"), Dam: argString(obj, "dam"),
			SireSire: argString(obj, "sire_sire"), SireDam: argString(obj, "sire_dam"),
			DamSire: argString(obj, "dam_sire"), DamDam: argString(obj, "dam_dam"),
		}
	}
	in := coi.CalculatorInput{Male: side(objectOf(args, "male")), Female: side(objectOf(args, "female"))}
	value, err := in.Inbreeding()
	if err != nil {
		switch {
		case errors.Is(err, coi.ErrCalculatorParents):
			return nil, &store.Error{Key: store.KeyCalculatorParents}
		case errors.Is(err, coi.ErrCalculatorSame):
			return nil, &store.Error{Key: store.KeyCalculatorSame}
		default:
			return nil, &store.Error{Key: store.KeyCalculatorConflict}
		}
	}
	return struct {
		Inbreeding      float64  `json:"inbreeding"`
		SharedAncestors []string `json:"shared_ancestors"`
	}{value, in.SharedAncestors()}, nil
}

func (s *Server) toolColorCalculator(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	parent := func(obj map[string]any) genetics.Parent {
		spread, _ := obj["spread"].(bool)
		return genetics.Parent{
			Base: argString(obj, "base"), HiddenBase: argString(obj, "hidden_base"),
			Pattern: argString(obj, "pattern"), HiddenPattern: argString(obj, "hidden_pattern"),
			Spread: spread,
		}
	}
	outcomes, err := genetics.Calculate(genetics.Input{
		Male: parent(objectOf(args, "male")), Female: parent(objectOf(args, "female")),
	})
	if err != nil {
		key := store.KeyCalculatorColour
		if errors.Is(err, genetics.ErrBaseColor) {
			key = store.KeyCalculatorBase
		} else if errors.Is(err, genetics.ErrPattern) {
			key = store.KeyCalculatorPattern
		} else if errors.Is(err, genetics.ErrHiddenFemCol) {
			key = store.KeyCalculatorFemaleBase
		} else if errors.Is(err, genetics.ErrHiddenColor) {
			key = store.KeyCalculatorHidden
		}
		return nil, &store.Error{Key: key}
	}
	return map[string]any{"outcomes": outcomes}, nil
}

func (s *Server) toolSaleLineGet(context.Context, json.RawMessage) (any, error) {
	line, err := service.LoadSaleLine(s.dbPath)
	if err != nil {
		return nil, err
	}
	return map[string]any{"line": line}, nil
}

func (s *Server) toolSaleLineSet(_ context.Context, raw json.RawMessage) (any, error) {
	line := argString(argsOf(raw), "line")
	if err := service.SaveSaleLine(s.dbPath, line); err != nil {
		return nil, err
	}
	saved, err := service.LoadSaleLine(s.dbPath)
	if err != nil {
		return nil, err
	}
	return map[string]any{"line": saved}, nil
}

func (s *Server) cardLabels() service.DocumentCardLabels {
	c := s.cat.T
	return service.DocumentCardLabels{
		Pigeon: c("cards.pigeon"), Date: c("cards.date"), Kind: c("cards.kind"), Product: c("cards.product"),
		Dose: c("cards.dose"), Vet: c("cards.vet"), Booster: c("cards.booster"), Footer: c("cards.footer"),
		Nest: c("cards.nest"), Pair: c("cards.pair"), Start: c("cards.start"), Status: c("cards.status"),
		Clutches: c("cards.clutches"), Eggs: c("cards.eggs"), Hatched: c("cards.hatched"), Lay: c("cards.lay"), Hatch: c("cards.hatch"),
	}
}

func (s *Server) toolHealthList(_ context.Context, raw json.RawMessage) (any, error) {
	rows, err := service.HealthRecords(s.dbPath, argString(argsOf(raw), "ring"))
	if err != nil {
		return nil, err
	}
	return map[string]any{"records": rows}, nil
}

func (s *Server) toolHealthAdd(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	return service.AddHealthRecord(s.dbPath, argString(args, "ring"), store.HealthRecordInput{
		Kind: argString(args, "kind"), Date: argString(args, "date"), Product: argString(args, "product"),
		Procedure: argString(args, "procedure"), Dose: argString(args, "dose"), Unit: argString(args, "unit"),
		Vet: argString(args, "vet"), BoosterDate: argString(args, "booster_date"), Notes: argString(args, "notes"),
	})
}

func (s *Server) toolHealthDelete(_ context.Context, raw json.RawMessage) (any, error) {
	if err := service.DeleteHealthRecord(s.dbPath, argString(argsOf(raw), "id")); err != nil {
		return nil, err
	}
	return map[string]any{"deleted": true}, nil
}

func (s *Server) toolHealthCertificate(_ context.Context, _ json.RawMessage) (any, error) {
	data, err := service.HealthCertificatePDF(s.dbPath, s.cat.T("health.cert.title"), s.cardLabels())
	if err != nil {
		return nil, err
	}
	return map[string]any{"bytes": len(data), "pdf_base64": base64.StdEncoding.EncodeToString(data)}, nil
}

func (s *Server) toolNestCard(_ context.Context, raw json.RawMessage) (any, error) {
	data, err := service.NestCardPDF(s.dbPath, argString(argsOf(raw), "pair_id"), s.cat.T("nest.card.title"), s.cardLabels())
	if err != nil {
		return nil, err
	}
	return map[string]any{"bytes": len(data), "pdf_base64": base64.StdEncoding.EncodeToString(data)}, nil
}

func (s *Server) toolProfileGet(context.Context, json.RawMessage) (any, error) {
	p, err := service.LoadLoftProfile(s.dbPath)
	if err != nil {
		return nil, err
	}
	return map[string]any{"name": p.Name, "contacts": p.Contacts, "has_logo": p.Logo != nil}, nil
}

func (s *Server) toolProfileSet(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	if err := service.SaveLoftProfile(s.dbPath, argString(args, "name"), argString(args, "contacts")); err != nil {
		return nil, err
	}
	p, err := service.LoadLoftProfile(s.dbPath)
	if err != nil {
		return nil, err
	}
	return map[string]any{"name": p.Name, "contacts": p.Contacts, "has_logo": p.Logo != nil}, nil
}

func (s *Server) toolLogoImport(_ context.Context, raw json.RawMessage) (any, error) {
	args := argsOf(raw)
	data, err := base64.StdEncoding.DecodeString(argString(args, "data_base64"))
	if err != nil {
		return nil, &store.Error{Key: store.KeyProfileLogoInvalid}
	}
	if err := service.ImportLoftLogo(s.dbPath, argString(args, "name"), data); err != nil {
		return nil, err
	}
	p, err := service.LoadLoftProfile(s.dbPath)
	if err != nil {
		return nil, err
	}
	return map[string]any{"has_logo": p.Logo != nil}, nil
}
