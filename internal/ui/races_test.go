// SPDX-License-Identifier: MIT

package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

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
