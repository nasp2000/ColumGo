// SPDX-License-Identifier: MIT

package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/core/classification"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

func uiRaceFixture(t *testing.T, withArrivals bool) (string, string, []*store.Pigeon) {
	t.Helper()
	db := filepath.Join(t.TempDir(), "data.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte", Country: "PT"})
	if err != nil {
		t.Fatal(err)
	}
	birds := make([]*store.Pigeon, 0, 3)
	for _, ring := range []string{"POR 24 7000401", "POR 24 7000402", "POR 24 7000403"} {
		bird, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: ring})
		if err != nil {
			t.Fatal(err)
		}
		birds = append(birds, bird)
	}
	race, err := s.CreateRace(store.RaceInput{
		Name: "Clássico", ReleaseAt: "2026-05-01T08:00:00Z", DistanceM: 500000,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, bird := range birds {
		if _, err := s.EnterRace(race.ID, store.RaceEntryInput{PigeonID: bird.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if withArrivals {
		for i, arrival := range []string{
			"2026-05-01T09:00:00Z", "2026-05-01T08:40:00Z",
		} {
			if _, err := service.RecordArrival(db, race.ID, birds[i].Ring, arrival); err != nil {
				t.Fatal(err)
			}
		}
	}
	return db, race.ID, birds
}

func newTestView(t *testing.T, db string) *RacesView {
	t.Helper()
	test.NewApp()
	window := test.NewWindow(nil)
	view := NewRacesTab(window, i18n.New("pt-PT"), db)
	window.SetContent(view.Content)
	waitCount(t, view, 1)
	return view
}

// waitCount waits until at least n worker results have reached the canvas.
func waitCount(t *testing.T, view *RacesView, n uint64) {
	t.Helper()
	tick := time.NewTicker(2 * time.Millisecond)
	defer tick.Stop()
	deadline := time.After(5 * time.Second)
	for view.appliedCount() < n {
		select {
		case <-tick.C:
		case <-deadline:
			t.Fatalf("worker applied %d results, want %d", view.appliedCount(), n)
		}
	}
}

// waitApplied waits for exactly one worker command to reach the canvas. The
// constructor's initial refresh has already been drained by newTestView.
func waitApplied(t *testing.T, view *RacesView, action func()) {
	t.Helper()
	before := view.appliedCount()
	action()
	waitCount(t, view, before+1)
}

// Typical case: the tab loads races, a button tap classifies through the
// worker, the table shows rings and the chart has one bar per ranked bird.
func TestRacesTabClassificationAndChart(t *testing.T) {
	db, raceID, birds := uiRaceFixture(t, true)
	view := newTestView(t, db)
	waitApplied(t, view, func() { test.Tap(view.Buttons["refresh"]) })
	if len(view.Select.Options) != 1 || !strings.Contains(view.Select.Selected, "Clássico") {
		t.Fatalf("select = %v, %q", view.Select.Options, view.Select.Selected)
	}

	view.Top.SetText("1")
	waitApplied(t, view, func() { test.Tap(view.Buttons["classify"]) })
	rows, cols := view.tableSize()
	if rows != 3 || cols != 5 {
		t.Fatalf("table = %d x %d", rows, cols)
	}
	if len(view.Chart.Objects) != 4 {
		t.Fatalf("chart objects = %d, want 4", len(view.Chart.Objects))
	}
	if !strings.Contains(view.Message.Text, "apurados") {
		t.Fatalf("message = %q", view.Message.Text)
	}
	label := widget.NewLabel("")
	view.updateCell(widget.TableCellID{Row: 1, Col: 1}, label)
	if label.Text != birds[1].Ring {
		t.Fatalf("table ring = %q, want %q", label.Text, birds[1].Ring)
	}
	view.updateCell(widget.TableCellID{Row: 1, Col: 4}, label)
	if label.Text != "Sim" {
		t.Fatalf("qualified cell = %q", label.Text)
	}
	view.mu.RLock()
	report := view.report
	view.mu.RUnlock()
	if report == nil || report.Race.ID != raceID || report.Classification.QualifiedCount != 1 {
		t.Fatalf("view report = %+v", report)
	}
}

// Limit cases: a race without arrivals has no result rows, the chart shows the
// empty message, and creating a second race updates the selector.
func TestRacesTabLimits(t *testing.T) {
	db, _, _ := uiRaceFixture(t, false)
	view := newTestView(t, db)
	waitApplied(t, view, func() { view.refresh() })
	waitApplied(t, view, func() { view.classify() })
	if rows, _ := view.tableSize(); rows != 1 {
		t.Fatalf("empty table rows = %d", rows)
	}
	if len(view.Chart.Objects) != 1 {
		t.Fatalf("empty chart objects = %d", len(view.Chart.Objects))
	}

	waitApplied(t, view, func() {
		view.Filter.SetSelected(view.cat.T("races.filter.treino"))
	})
	if len(view.Select.Options) != 0 || view.Select.Selected != "" {
		t.Fatalf("empty kind filter = %v, %q", view.Select.Options, view.Select.Selected)
	}
	waitApplied(t, view, func() {
		view.Filter.SetSelected(view.cat.T("races.filter.all"))
	})

	view.Name.SetText("Segundo")
	view.Distance.SetText("300 km")
	view.Release.SetText("2026-05-02T08:00")
	waitApplied(t, view, func() { view.createRace() })
	if len(view.Select.Options) != 2 || !strings.Contains(view.Select.Selected, "Segundo") {
		t.Fatalf("options = %v, selected = %q", view.Select.Options, view.Select.Selected)
	}
}

// Invalid inputs stay on the tab as translated messages; no worker command
// writes when a race is missing or the apurados field is not a number.
func TestRacesTabInvalidInputs(t *testing.T) {
	db, raceID, birds := uiRaceFixture(t, false)
	view := newTestView(t, db)
	waitApplied(t, view, func() { view.refresh() })

	view.Top.SetText("-3")
	waitApplied(t, view, func() { view.classify() })
	if !strings.Contains(view.Message.Text, "Número de apurados inválido") {
		t.Fatalf("invalid top message = %q", view.Message.Text)
	}

	view.Top.SetText("")
	view.Ring.SetText("POR 24 9999999")
	waitApplied(t, view, func() { view.inscribe() })
	if !strings.Contains(view.Message.Text, "Pombo não encontrado") {
		t.Fatalf("unknown ring message = %q", view.Message.Text)
	}

	view.Ring.SetText(birds[0].Ring)
	view.Arrival.SetText("agora")
	waitApplied(t, view, func() { view.recordArrival() })
	if !strings.HasPrefix(view.Message.Text, "Erro:") {
		t.Fatalf("invalid arrival message = %q", view.Message.Text)
	}
	if rows, _ := view.tableSize(); rows != 1 {
		t.Fatalf("invalid commands changed the table: %d rows", rows)
	}
	if raceID == "" {
		t.Fatal("fixture race id is empty")
	}
}

// Typical case: the rule widgets build the profile used by classification and
// the table renders the configured unit and rounding.
func TestRacesTabProfileRules(t *testing.T) {
	db, _, _ := uiRaceFixture(t, true)
	view := newTestView(t, db)

	view.Unit.SetSelected(view.cat.T("races.unit.kmh"))
	view.Rounding.SetText("0")
	view.TieBreak.SetSelected(view.cat.T("races.profile.tie.ring"))
	view.Minimum.SetText("2")
	view.Top.SetText("1")
	profile, err := view.profileFromForm()
	if err != nil {
		t.Fatal(err)
	}
	if profile.Unit != "km/h" || profile.RoundingDigits != 0 || profile.TieBreak != "ring" ||
		profile.MinParticipants != 2 || profile.QualifyTop != 1 {
		t.Fatalf("form profile = %+v", profile)
	}

	waitApplied(t, view, func() { test.Tap(view.Buttons["classify"]) })
	label := widget.NewLabel("")
	view.updateCell(widget.TableCellID{Row: 1, Col: 2}, label)
	if label.Text != "750 km/h" {
		t.Fatalf("speed cell = %q, want %q", label.Text, "750 km/h")
	}
	view.mu.RLock()
	report := view.report
	view.mu.RUnlock()
	if report == nil || report.Profile.RoundingDigits != 0 ||
		report.Classification.QualifiedCount != 1 {
		t.Fatalf("view report = %+v", report)
	}

	// The same rules remain in force when an arrival refreshes the table.
	view.Ring.SetText("POR 24 7000403")
	view.Arrival.SetText("2026-05-01T08:50")
	waitApplied(t, view, func() { test.Tap(view.Buttons["arrival"]) })
	view.mu.RLock()
	report = view.report
	view.mu.RUnlock()
	if report == nil || report.Profile.Unit != "km/h" || report.Profile.RoundingDigits != 0 {
		t.Fatalf("refreshed report profile = %+v", report)
	}
}

// Limit cases: a fresh tab starts on the neutral rules and empty numeric
// fields keep the same defaults, while extreme accepted values are preserved.
func TestRacesTabProfileRuleLimits(t *testing.T) {
	db, _, _ := uiRaceFixture(t, false)
	view := newTestView(t, db)
	defaults := classification.DefaultProfile()

	profile, err := view.profileFromForm()
	if err != nil || profile != defaults {
		t.Fatalf("default form profile = %+v, %v", profile, err)
	}
	view.Rounding.SetText("")
	view.Minimum.SetText("")
	view.Top.SetText("")
	profile, err = view.profileFromForm()
	if err != nil || profile != defaults {
		t.Fatalf("empty form profile = %+v, %v", profile, err)
	}

	view.Rounding.SetText("6")
	view.Minimum.SetText("99")
	view.Top.SetText("999")
	profile, err = view.profileFromForm()
	if err != nil || profile.RoundingDigits != 6 || profile.MinParticipants != 99 ||
		profile.QualifyTop != 999 {
		t.Fatalf("boundary form profile = %+v, %v", profile, err)
	}
}

// Invalid inputs are reported on the tab in both languages and no worker
// command replaces the current classification.
func TestRacesTabInvalidProfileRules(t *testing.T) {
	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		for _, key := range []string{
			"races.unit.mmin", "races.unit.kmh", "races.unit.mph",
			"races.profile.title", "races.profile.unit", "races.profile.rounding",
			"races.profile.tie", "races.profile.tie.flight", "races.profile.tie.ring",
			"races.profile.minimum",
		} {
			if got := cat.T(key); got == key {
				t.Errorf("%s: missing translation for %q", lang, key)
			}
		}
	}

	db, _, _ := uiRaceFixture(t, true)
	view := newTestView(t, db)
	waitApplied(t, view, func() { test.Tap(view.Buttons["classify"]) })
	rows, cols := view.tableSize()

	view.Rounding.SetText("7")
	waitApplied(t, view, func() { test.Tap(view.Buttons["classify"]) })
	if !strings.Contains(view.Message.Text, "Casas decimais inválidas") {
		t.Fatalf("invalid rounding message = %q", view.Message.Text)
	}
	view.Rounding.SetText("1")
	view.Minimum.SetText("0")
	waitApplied(t, view, func() { test.Tap(view.Buttons["classify"]) })
	if !strings.Contains(view.Message.Text, "Mínimo de participantes inválido") {
		t.Fatalf("invalid minimum message = %q", view.Message.Text)
	}
	if nowRows, nowCols := view.tableSize(); nowRows != rows || nowCols != cols {
		t.Fatalf("invalid rules changed the table: %d x %d", nowRows, nowCols)
	}
}

// Typical case: the window creates a treino, shows its kind in the selector,
// and the filter switches between all races, treinos and concursos.
func TestRacesTabTreinoCreationAndFilter(t *testing.T) {
	db, _, _ := uiRaceFixture(t, false)
	view := newTestView(t, db)

	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		for _, key := range []string{
			"races.kind.concurso", "races.kind.treino", "races.kind.solta",
			"races.kind.one.loft", "races.kind.other",
			"races.filter.all", "races.filter.concurso", "races.filter.treino",
		} {
			if got := cat.T(key); got == key {
				t.Errorf("%s: missing translation for %q", lang, key)
			}
		}
	}

	view.Kind.SetSelected(view.cat.T("races.kind.treino"))
	view.Name.SetText("Treino de solta")
	view.Release.SetText("2026-05-02T08:00")
	view.Distance.SetText("300 km")
	waitApplied(t, view, func() { test.Tap(view.Buttons["create"]) })

	races, err := service.Races(db)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, race := range races {
		if race.Name == "Treino de solta" && race.Kind == "treino" {
			found = true
		}
	}
	if !found {
		t.Fatalf("created races = %+v", races)
	}
	if len(view.Select.Options) != 2 ||
		!strings.Contains(view.Select.Selected, "Treino de solta") ||
		!strings.Contains(view.Select.Selected, view.cat.T("races.kind.treino")) {
		t.Fatalf("selector = %v, %q", view.Select.Options, view.Select.Selected)
	}

	waitApplied(t, view, func() {
		view.Filter.SetSelected(view.cat.T("races.filter.treino"))
	})
	if len(view.Select.Options) != 1 ||
		!strings.Contains(view.Select.Selected, "Treino de solta") {
		t.Fatalf("treino filter = %v, %q", view.Select.Options, view.Select.Selected)
	}
	waitApplied(t, view, func() {
		view.Filter.SetSelected(view.cat.T("races.filter.concurso"))
	})
	if len(view.Select.Options) != 1 ||
		!strings.Contains(view.Select.Selected, "Clássico") {
		t.Fatalf("concurso filter = %v, %q", view.Select.Options, view.Select.Selected)
	}
	waitApplied(t, view, func() {
		view.Filter.SetSelected(view.cat.T("races.filter.all"))
	})
	if len(view.Select.Options) != 2 {
		t.Fatalf("all filter = %v", view.Select.Options)
	}
}

// Limit cases: the first choice and the default index keep the store's
// neutral kind and the unfiltered list. Degenerate indices never hide data.
func TestRaceKindAndFilterIndices(t *testing.T) {
	if got := raceKindForIndex(0); got != "concurso" {
		t.Fatalf("first kind = %q", got)
	}
	if got := raceKindForIndex(1); got != "treino" {
		t.Fatalf("second kind = %q", got)
	}
	if got := raceFilterForIndex(0); got != "" {
		t.Fatalf("first filter = %q", got)
	}
	if got := raceFilterForIndex(2); got != "treino" {
		t.Fatalf("third filter = %q", got)
	}
	for _, index := range []int{-1, 99} {
		if got := raceKindForIndex(index); got != "concurso" {
			t.Errorf("index %d kind = %q", index, got)
		}
		if got := raceFilterForIndex(index); got != "" {
			t.Errorf("index %d filter = %q", index, got)
		}
	}

	view := &RacesView{cat: i18n.New("pt-PT")}
	for _, tc := range []struct{ kind, want string }{
		{"treino", "races.kind.treino"},
		{"one loft", "races.kind.one.loft"},
		{"", "races.kind.concurso"},
		{"inventado", "races.kind.other"},
	} {
		if got := view.kindLabel(tc.kind); got != view.cat.T(tc.want) {
			t.Errorf("kind %q label = %q, want %q", tc.kind, got, view.cat.T(tc.want))
		}
	}
}
