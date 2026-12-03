// SPDX-License-Identifier: MIT

// Package nav is the single catalogue of the menu bar, tabs and dashboard
// cards. The window and the MCP audit both read it, so an option cannot be
// listed to the assistant without existing in the interface.
package nav

// Action identifies what a menu entry does.
type Action string

const (
	ActionBackup      Action = "backup"
	ActionRestore     Action = "restore"
	ActionQuit        Action = "quit"
	ActionViewRaces   Action = "view_races"
	ActionViewSamples Action = "view_samples"
	ActionImportCSV   Action = "import_csv"
	ActionExportCSV   Action = "export_csv"
	ActionDataFolder  Action = "data_folder"
	ActionLoadSamples Action = "load_samples"
	ActionPedigree    Action = "pedigree"
	ActionFlyer       Action = "flyer"
	ActionHelp        Action = "help"
	ActionGitHub      Action = "github"
	ActionAbout       Action = "about"
)

// Item is one menu entry. Separator entries have no action or label.
type Item struct {
	Action    Action `json:"action,omitempty"`
	LabelKey  string `json:"label_key,omitempty"`
	Separator bool   `json:"separator,omitempty"`
	Checked   bool   `json:"checked,omitempty"`
}

// Group is one top-level menu.
type Group struct {
	LabelKey string `json:"label_key"`
	Items    []Item `json:"items"`
}

// Menus is the complete menu catalogue. Items that are conditionally hidden
// (races, sample loader) are marked Checked and filtered by the window.
func Menus() []Group {
	return []Group{
		{LabelKey: "menu.file", Items: []Item{
			{Action: ActionBackup, LabelKey: "menu.file.backup"},
			{Action: ActionRestore, LabelKey: "menu.file.restore"},
			{Separator: true},
			{Action: ActionQuit, LabelKey: "menu.file.quit"},
		}},
		{LabelKey: "menu.view", Items: []Item{
			{Action: ActionViewRaces, LabelKey: "menu.view.races", Checked: true},
			{Action: ActionViewSamples, LabelKey: "menu.view.samples", Checked: true},
		}},
		{LabelKey: "menu.data", Items: []Item{
			{Action: ActionImportCSV, LabelKey: "menu.data.import"},
			{Action: ActionExportCSV, LabelKey: "menu.data.export"},
			{Separator: true},
			{Action: ActionDataFolder, LabelKey: "menu.data.folder"},
			{Separator: true},
			{Action: ActionLoadSamples, LabelKey: "menu.samples.load"},
		}},
		{LabelKey: "menu.documents", Items: []Item{
			{Action: ActionPedigree, LabelKey: "menu.documents.pedigree"},
			{Action: ActionFlyer, LabelKey: "menu.documents.flyer"},
		}},
		{LabelKey: "menu.help", Items: []Item{
			{Action: ActionHelp, LabelKey: "menu.help.contents"},
			{Action: ActionGitHub, LabelKey: "menu.help.github"},
			{Separator: true},
			{Action: ActionAbout, LabelKey: "menu.about"},
		}},
	}
}

// Tab is one main window page.
type Tab struct {
	Key      string
	LabelKey string
}

// Tabs is the complete page order.
func Tabs() []Tab {
	return []Tab{
		{Key: "dashboard", LabelKey: "nav.dashboard"},
		{Key: "pigeons", LabelKey: "nav.pigeons"},
		{Key: "breeding", LabelKey: "nav.breeding"},
		{Key: "races", LabelKey: "nav.races"},
		{Key: "contacts", LabelKey: "nav.contacts"},
		{Key: "tree", LabelKey: "nav.family.tree"},
		{Key: "settings", LabelKey: "nav.settings"},
	}
}

// Card is one clickable dashboard card and the tab it opens.
type Card struct {
	Key      string
	LabelKey string
	Tab      string
}

// Cards is the complete dashboard navigation.
func Cards() []Card {
	return []Card{
		{Key: "total", LabelKey: "dashboard.total", Tab: "pigeons"},
		{Key: "active", LabelKey: "dashboard.active", Tab: "pigeons"},
		{Key: "pairs", LabelKey: "dashboard.pairs", Tab: "breeding"},
		{Key: "contacts", LabelKey: "dashboard.contacts", Tab: "contacts"},
	}
}

// Actions returns every menu action in catalogue order.
func Actions() []Action {
	var out []Action
	for _, group := range Menus() {
		for _, item := range group.Items {
			if item.Action != "" {
				out = append(out, item.Action)
			}
		}
	}
	return out
}
