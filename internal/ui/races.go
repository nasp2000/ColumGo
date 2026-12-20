// SPDX-License-Identifier: MIT

// Package ui contains the Fyne screens. Only this layer imports the graphical
// toolkit; every operation is executed by a worker and applied to the canvas
// from the interface thread.
package ui

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/core/classification"
	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/platform"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// raceOutcome is the result of one worker command. Only one field is used per
// command, which keeps the worker and its callbacks a single, simple type.
type raceOutcome struct {
	races  []store.Race
	report *service.RaceReport
	rows   []store.RaceResultRow
	result *store.RaceResultReport
	path   string
	notice string
	err    error
}

type raceJob struct {
	run   func() raceOutcome
	apply func(raceOutcome)
}

// RacesView is the Concursos tab. Its exported fields let the window embed it
// and let headless tests inspect the same widgets the user sees.
type RacesView struct {
	Content fyne.CanvasObject
	Select  *widget.Select
	Table   *widget.Table
	Chart   *fyne.Container
	Message *widget.Label

	Name     *widget.Entry
	Release  *widget.Entry
	Distance *widget.Entry
	Ring     *widget.Entry
	Arrival  *widget.Entry
	Top      *widget.Entry
	Kind     *widget.Select
	Filter   *widget.Select
	Unit     *widget.Select
	Rounding *widget.Entry
	TieBreak *widget.Select
	Minimum  *widget.Entry
	Mapping  *widget.Entry
	Buttons  map[string]*widget.Button

	window fyne.Window
	cat    *i18n.Catalog
	dbPath string

	mu          sync.RWMutex
	races       []store.Race
	raceOptions []string
	raceIDs     []string
	report      *service.RaceReport

	jobs    chan raceJob
	applied uint64
}

// NewRacesTab builds the tab and starts its single worker. No store or file
// operation runs on the interface goroutine.
func NewRacesTab(w fyne.Window, cat *i18n.Catalog, dbPath string) *RacesView {
	v := &RacesView{
		window: w, cat: cat, dbPath: dbPath,
		jobs: make(chan raceJob, 32),
	}
	v.Select = widget.NewSelect(nil, func(string) {})
	v.Message = widget.NewLabel("")
	v.Message.Wrapping = fyne.TextWrapWord
	v.Name = widget.NewEntry()
	v.Release = widget.NewEntry()
	v.Distance = widget.NewEntry()
	v.Ring = widget.NewEntry()
	v.Arrival = widget.NewEntry()
	v.Top = widget.NewEntry()
	v.Mapping = widget.NewEntry()
	kindOptions := []string{cat.T("races.kind.concurso"), cat.T("races.kind.treino")}
	v.Kind = widget.NewSelect(kindOptions, func(string) {})
	v.Kind.SetSelected(kindOptions[0])
	filterOptions := []string{
		cat.T("races.filter.all"), cat.T("races.filter.concurso"), cat.T("races.filter.treino"),
	}
	v.Filter = widget.NewSelect(filterOptions, func(string) {})
	v.Filter.SetSelected(filterOptions[0])
	v.Filter.OnChanged = func(string) { v.refresh() }
	unitOptions := []string{
		cat.T("races.unit.mmin"), cat.T("races.unit.kmh"), cat.T("races.unit.mph"),
	}
	v.Unit = widget.NewSelect(unitOptions, func(string) {})
	v.Unit.SetSelected(unitOptions[0])
	v.Rounding = widget.NewEntry()
	v.Rounding.SetText(strconv.Itoa(classification.DefaultProfile().RoundingDigits))
	tieOptions := []string{
		cat.T("races.profile.tie.flight"), cat.T("races.profile.tie.ring"),
	}
	v.TieBreak = widget.NewSelect(tieOptions, func(string) {})
	v.TieBreak.SetSelected(tieOptions[0])
	v.Minimum = widget.NewEntry()
	v.Minimum.SetText(strconv.Itoa(classification.DefaultProfile().MinParticipants))
	v.Name.SetPlaceHolder(cat.T("races.name"))
	v.Release.SetPlaceHolder(cat.T("races.release"))
	v.Distance.SetPlaceHolder(cat.T("races.distance"))
	v.Ring.SetPlaceHolder(cat.T("races.ring"))
	v.Arrival.SetPlaceHolder(cat.T("races.arrival.time"))
	v.Top.SetPlaceHolder(cat.T("races.qualify.top"))
	v.Rounding.SetPlaceHolder(cat.T("races.profile.rounding"))
	v.Minimum.SetPlaceHolder(cat.T("races.profile.minimum"))
	v.Mapping.SetPlaceHolder(cat.T("races.mapping"))

	v.Buttons = map[string]*widget.Button{
		"refresh":  widget.NewButton(cat.T("races.refresh"), v.refresh),
		"classify": widget.NewButton(cat.T("races.classify"), v.classify),
		"report":   widget.NewButton(cat.T("races.report"), v.generateReport),
		"import":   widget.NewButton(cat.T("races.import"), v.chooseImportFile),
		"create":   widget.NewButton(cat.T("races.create"), v.createRace),
		"inscribe": widget.NewButton(cat.T("races.inscribe"), v.inscribe),
		"arrival":  widget.NewButton(cat.T("races.arrival"), v.recordArrival),
	}
	v.Table = widget.NewTable(v.tableSize, v.tableCell, v.updateCell)
	v.Table.SetRowHeight(0, 30)
	v.fitColumns()
	v.Chart = container.New(&raceBarsLayout{}, widget.NewLabel(cat.T("races.chart.title")))

	create := container.NewVBox(
		widget.NewLabelWithStyle(cat.T("races.create.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewGridWithColumns(4, v.Name, v.Release, v.Distance, v.Kind),
		container.NewHBox(v.Buttons["create"]),
	)
	rules := container.NewVBox(
		widget.NewLabelWithStyle(cat.T("races.profile.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewGridWithColumns(4,
			container.NewVBox(widget.NewLabel(cat.T("races.profile.unit")), v.Unit),
			container.NewVBox(widget.NewLabel(cat.T("races.profile.rounding")), v.Rounding),
			container.NewVBox(widget.NewLabel(cat.T("races.profile.tie")), v.TieBreak),
			container.NewVBox(widget.NewLabel(cat.T("races.profile.minimum")), v.Minimum),
		),
	)
	entries := container.NewVBox(
		widget.NewLabelWithStyle(cat.T("races.entries.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewGridWithColumns(4, v.Ring, v.Arrival, v.Top, v.Mapping),
		container.NewHBox(v.Buttons["inscribe"], v.Buttons["arrival"]),
	)
	top := container.NewVBox(
		widget.NewLabelWithStyle(cat.T("races.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewHBox(v.Select, v.Filter, v.Buttons["refresh"], v.Buttons["classify"],
			v.Buttons["report"], v.Buttons["import"]),
		v.Message,
	)
	body := container.NewVSplit(
		container.NewBorder(nil, nil, nil, nil, v.Table),
		container.NewVBox(widget.NewLabel(cat.T("races.chart.title")), v.Chart),
	)
	v.Content = container.NewPadded(container.NewBorder(
		container.NewVBox(top, create, rules, entries), nil, nil, nil, body,
	))

	go raceWorker(v.jobs)
	v.refresh()
	return v
}

func raceWorker(jobs <-chan raceJob) {
	for job := range jobs {
		outcome := job.run()
		result := outcome
		fyne.Do(func() { job.apply(result) })
	}
}

// appliedCount is the number of worker results already applied to the widgets.
// It gives headless tests a deterministic point to wait for without callbacks.
func (v *RacesView) appliedCount() uint64 {
	return atomic.LoadUint64(&v.applied)
}

func (v *RacesView) finish() {
	atomic.AddUint64(&v.applied, 1)
}

func (v *RacesView) submit(run func() raceOutcome, apply func(raceOutcome)) {
	job := raceJob{run: run, apply: apply}
	select {
	case v.jobs <- job:
	default:
		go func() { v.jobs <- job }()
	}
}

func (v *RacesView) refresh() {
	v.submit(func() raceOutcome {
		races, err := service.Races(v.dbPath)
		return raceOutcome{races: races, err: err}
	}, func(outcome raceOutcome) {
		if outcome.err != nil {
			v.showError(outcome.err)
			v.finish()
			return
		}
		visible := service.FilterRaces(outcome.races, raceFilterForIndex(v.Filter.SelectedIndex()))
		options := make([]string, 0, len(visible))
		ids := make([]string, 0, len(visible))
		for _, race := range visible {
			options = append(options, v.raceOption(race))
			ids = append(ids, race.ID)
		}
		v.setRaceOptions(visible, options, ids, false)
		v.Message.SetText(v.cat.Tf("races.message.races", len(options)))
		v.finish()
	})
}

// raceKindForIndex maps the create form's choice to the stored kind. Only
// concursos and treinos are exposed in the window; other kinds stay available
// through the headless command line.
func raceKindForIndex(index int) string {
	if index == 1 {
		return "treino"
	}
	return "concurso"
}

// raceFilterForIndex maps the filter choice to a kind key. An empty key keeps
// every race, including kinds not offered in the window.
func raceFilterForIndex(index int) string {
	switch index {
	case 1:
		return "concurso"
	case 2:
		return "treino"
	default:
		return ""
	}
}

func (v *RacesView) kindLabel(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "treino":
		return v.cat.T("races.kind.treino")
	case "solta":
		return v.cat.T("races.kind.solta")
	case "one loft":
		return v.cat.T("races.kind.one.loft")
	case "":
		return v.cat.T("races.kind.concurso")
	default:
		return v.cat.T("races.kind.other")
	}
}

func (v *RacesView) raceOption(race store.Race) string {
	id := race.ID
	if len(id) > 8 {
		id = id[:8]
	}
	return fmt.Sprintf("%s [%s] %s", race.Name, id, v.kindLabel(race.Kind))
}

func (v *RacesView) selectedRaceID() string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	selected := v.Select.Selected
	for i, option := range v.raceOptions {
		if option == selected {
			return v.raceIDs[i]
		}
	}
	return ""
}

// profileFromForm maps the visible choices to neutral rule keys by position,
// so a translated label never becomes a rule value, then validates every rule
// in the service layer.
func (v *RacesView) profileFromForm() (classification.Profile, error) {
	units := []string{"m/min", "km/h", "mph"}
	unit := units[0]
	if index := v.Unit.SelectedIndex(); index >= 0 && index < len(units) {
		unit = units[index]
	}
	tieBreaks := []string{"flight", "ring"}
	tie := tieBreaks[0]
	if index := v.TieBreak.SelectedIndex(); index >= 0 && index < len(tieBreaks) {
		tie = tieBreaks[index]
	}
	return service.ParseClassificationProfile(unit, v.Rounding.Text,
		tie, v.Minimum.Text, v.Top.Text)
}

func (v *RacesView) classify() {
	raceID := v.selectedRaceID()
	if raceID == "" {
		v.Message.SetText(v.cat.T("races.select.required"))
		v.finish()
		return
	}
	profile, err := v.profileFromForm()
	if err != nil {
		v.showError(err)
		v.finish()
		return
	}
	v.submit(func() raceOutcome {
		report, err := service.RaceReportFor(v.dbPath, raceID, profile)
		return raceOutcome{report: report, err: err}
	}, func(outcome raceOutcome) {
		if outcome.err != nil {
			v.showError(outcome.err)
			v.finish()
			return
		}
		v.applyReport(outcome.report)
		report := outcome.report.Classification
		v.Message.SetText(v.cat.Tf("races.message.classified", report.Arrived,
			len(report.Ranks), report.QualifiedCount))
		v.finish()
	})
}

// applyReport is always called from the interface thread.
func (v *RacesView) applyReport(report *service.RaceReport) {
	v.mu.Lock()
	v.report = report
	v.mu.Unlock()
	v.fitColumns()
	v.Table.Refresh()
	v.setChart(report)
}

func (v *RacesView) setChart(report *service.RaceReport) {
	objects := make([]fyne.CanvasObject, 0)
	fractions := make([]float64, 0)
	if report != nil {
		ranks := report.Classification.Ranks
		if len(ranks) > 8 {
			ranks = ranks[:8]
		}
		peak := 0.0
		for _, rank := range ranks {
			if rank.Speed > peak {
				peak = rank.Speed
			}
		}
		if peak <= 0 {
			peak = 1
		}
		for _, rank := range ranks {
			objects = append(objects, widget.NewLabel(fmt.Sprintf("%d  %s", rank.Position, rank.Ring)))
			bar := canvas.NewRectangle(color.NRGBA{R: 43, G: 122, B: 120, A: 255})
			objects = append(objects, bar)
			fractions = append(fractions, rank.Speed/peak)
		}
	}
	if len(objects) == 0 {
		objects = append(objects, widget.NewLabel(v.cat.T("races.empty")))
		fractions = append(fractions, 1)
	}
	v.Chart.Layout = &raceBarsLayout{fractions: fractions}
	v.Chart.Objects = objects
	v.Chart.Refresh()
}

func (v *RacesView) tableSize() (int, int) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	rows := 1
	if v.report != nil {
		rows += len(v.report.Classification.Ranks)
	}
	return rows, 5
}

func (v *RacesView) tableCell() fyne.CanvasObject {
	return widget.NewLabel("")
}

func (v *RacesView) raceHeaders() []string {
	return []string{
		v.cat.T("races.column.position"), v.cat.T("races.column.ring"),
		v.cat.T("races.column.speed"), v.cat.T("races.column.flight"),
		v.cat.T("races.column.qualified"),
	}
}

// raceCell formats one classification cell. It is shared by the table
// renderer and the column width measurement.
func (v *RacesView) raceCell(report *service.RaceReport, index, col int) string {
	if report == nil || index >= len(report.Classification.Ranks) {
		return ""
	}
	rank := report.Classification.Ranks[index]
	switch col {
	case 0:
		return fmt.Sprintf("%d", rank.Position)
	case 1:
		return rank.Ring
	case 2:
		return fmt.Sprintf("%.*f %s", report.Profile.RoundingDigits, rank.Speed, rank.Unit)
	case 3:
		return fmt.Sprintf("%d %s", rank.FlightS, v.cat.T("races.unit.seconds"))
	default:
		for _, bird := range report.Classification.Qualified {
			if bird.Ring == rank.Ring {
				return v.cat.T("races.yes")
			}
		}
		return ""
	}
}

// fitColumns sizes every column to its header and widest classification cell.
func (v *RacesView) fitColumns() {
	const minWidth, maxWidth float32 = 48, 420
	v.mu.RLock()
	report := v.report
	v.mu.RUnlock()
	for col, heading := range v.raceHeaders() {
		width := fyne.MeasureText(heading, theme.TextSize(), fyne.TextStyle{Bold: true}).Width + 24
		if width < minWidth {
			width = minWidth
		}
		if report != nil {
			for row := range report.Classification.Ranks {
				if w := fyne.MeasureText(v.raceCell(report, row, col), theme.TextSize(), fyne.TextStyle{}).Width + 24; w > width {
					width = w
				}
			}
		}
		if width > maxWidth {
			width = maxWidth
		}
		v.Table.SetColumnWidth(col, width)
	}
}

func (v *RacesView) updateCell(id widget.TableCellID, object fyne.CanvasObject) {
	label := object.(*widget.Label)
	label.Truncation = fyne.TextTruncateEllipsis
	if id.Row == 0 {
		label.TextStyle = fyne.TextStyle{Bold: true}
		label.SetText(v.raceHeaders()[id.Col])
		return
	}
	label.TextStyle = fyne.TextStyle{}
	v.mu.RLock()
	report := v.report
	v.mu.RUnlock()
	label.SetText(v.raceCell(report, id.Row-1, id.Col))
}

func (v *RacesView) createRace() {
	name := v.Name.Text
	distance, err := service.ParseRaceDistance(v.Distance.Text)
	if err != nil {
		v.showError(err)
		v.finish()
		return
	}
	release := v.Release.Text
	kind := raceKindForIndex(v.Kind.SelectedIndex())
	v.submit(func() raceOutcome {
		race, err := service.CreateRace(v.dbPath, store.RaceInput{
			Name: name, ReleaseAt: release, DistanceM: distance, Kind: kind,
		})
		if err != nil {
			return raceOutcome{err: err}
		}
		races, err := service.Races(v.dbPath)
		return raceOutcome{races: races, notice: race.Name, err: err}
	}, func(outcome raceOutcome) {
		if outcome.err != nil {
			v.showError(outcome.err)
			v.finish()
			return
		}
		v.applyRaces(outcome.races)
		v.Message.SetText(v.cat.Tf("races.message.created", outcome.notice))
		v.finish()
	})
}

func (v *RacesView) applyRaces(races []store.Race) {
	visible := service.FilterRaces(races, raceFilterForIndex(v.Filter.SelectedIndex()))
	options := make([]string, 0, len(visible))
	ids := make([]string, 0, len(visible))
	for _, race := range visible {
		options = append(options, v.raceOption(race))
		ids = append(ids, race.ID)
	}
	v.setRaceOptions(visible, options, ids, true)
}

// setRaceOptions swaps the selector contents and keeps the selection valid.
// A refresh keeps the current race when it remains visible; creation selects
// the newly added race. An empty list clears the selection so no stale id is
// used by later commands.
func (v *RacesView) setRaceOptions(races []store.Race, options, ids []string, selectLast bool) {
	v.mu.Lock()
	v.races, v.raceOptions, v.raceIDs = races, options, ids
	v.mu.Unlock()
	v.Select.SetOptions(options)
	if len(options) == 0 {
		v.Select.ClearSelected()
		return
	}
	if selectLast {
		v.Select.SetSelected(options[len(options)-1])
		return
	}
	selected := v.Select.Selected
	for _, option := range options {
		if option == selected {
			return
		}
	}
	v.Select.SetSelected(options[0])
}

func (v *RacesView) inscribe() {
	raceID, ring := v.selectedRaceID(), v.Ring.Text
	if raceID == "" {
		v.Message.SetText(v.cat.T("races.select.required"))
		v.finish()
		return
	}
	profile, err := v.profileFromForm()
	if err != nil {
		v.showError(err)
		v.finish()
		return
	}
	v.submit(func() raceOutcome {
		if _, err := service.Inscribe(v.dbPath, raceID, ring); err != nil {
			return raceOutcome{err: err}
		}
		report, err := service.RaceReportFor(v.dbPath, raceID, profile)
		return raceOutcome{report: report, notice: ring, err: err}
	}, func(outcome raceOutcome) {
		if outcome.err != nil {
			v.showError(outcome.err)
			v.finish()
			return
		}
		v.applyReport(outcome.report)
		v.Message.SetText(v.cat.Tf("races.message.inscribed", outcome.notice))
		v.finish()
	})
}

func (v *RacesView) recordArrival() {
	raceID, ring, arrival := v.selectedRaceID(), v.Ring.Text, v.Arrival.Text
	if raceID == "" {
		v.Message.SetText(v.cat.T("races.select.required"))
		v.finish()
		return
	}
	profile, err := v.profileFromForm()
	if err != nil {
		v.showError(err)
		v.finish()
		return
	}
	v.submit(func() raceOutcome {
		if _, err := service.RecordArrival(v.dbPath, raceID, ring, arrival); err != nil {
			return raceOutcome{err: err}
		}
		report, err := service.RaceReportFor(v.dbPath, raceID, profile)
		return raceOutcome{report: report, notice: ring, err: err}
	}, func(outcome raceOutcome) {
		if outcome.err != nil {
			v.showError(outcome.err)
			v.finish()
			return
		}
		v.applyReport(outcome.report)
		v.Message.SetText(v.cat.Tf("races.message.arrival", outcome.notice))
		v.finish()
	})
}

func (v *RacesView) generateReport() {
	raceID := v.selectedRaceID()
	if raceID == "" {
		v.Message.SetText(v.cat.T("races.select.required"))
		v.finish()
		return
	}
	profile, err := v.profileFromForm()
	if err != nil {
		v.showError(err)
		v.finish()
		return
	}
	labels := v.reportLabels()
	short := raceID
	if len(short) > 8 {
		short = short[:8]
	}
	v.submit(func() raceOutcome {
		dir, err := platform.ExportsDir()
		if err != nil {
			return raceOutcome{err: err}
		}
		path := filepath.Join(dir, "race-"+short+".pdf")
		pdf, err := service.RaceReportPDF(v.dbPath, raceID, profile, labels)
		if err == nil {
			err = os.WriteFile(path, pdf, 0o644)
		}
		return raceOutcome{path: path, err: err}
	}, func(outcome raceOutcome) {
		if outcome.err != nil {
			v.showError(outcome.err)
			v.finish()
			return
		}
		v.Message.SetText(v.cat.Tf("races.message.report", outcome.path))
		v.finish()
	})
}

func (v *RacesView) reportLabels() doc.RaceReportLabels {
	return doc.RaceReportLabels{
		Title: v.cat.T("races.report.title"), Race: v.cat.T("races.report.race"),
		Organisation: v.cat.T("races.organisation"), Distance: v.cat.T("races.distance"),
		DistanceUnit: v.cat.T("races.unit.metres"), Date: v.cat.T("races.release"),
		Position: v.cat.T("races.column.position"), Ring: v.cat.T("races.column.ring"),
		Speed: v.cat.T("races.column.speed"), Flight: v.cat.T("races.column.flight"),
		FlightUnit: v.cat.T("races.unit.seconds"), Qualified: v.cat.T("races.report.qualified"),
		Yes: v.cat.T("races.yes"), Arrived: v.cat.T("races.report.arrived"),
		Excluded: v.cat.T("races.report.excluded"), Minimum: v.cat.T("races.report.minimum"),
		Invalid: v.cat.T("races.report.invalid"), Chart: v.cat.T("races.chart.title"),
		Footer: v.cat.T("races.report.footer"), Empty: v.cat.T("races.empty"),
	}
}

func (v *RacesView) chooseImportFile() {
	raceID := v.selectedRaceID()
	if raceID == "" {
		v.Message.SetText(v.cat.T("races.select.required"))
		return
	}
	mapping := v.Mapping.Text
	open := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil || reader == nil {
			return
		}
		path := reader.URI().Path()
		_ = reader.Close()
		v.previewImport(raceID, path, mapping)
	}, v.window)
	open.Resize(fyne.NewSize(920, 620))
	open.Show()
}

func (v *RacesView) previewImport(raceID, path, mapping string) {
	v.submit(func() raceOutcome {
		rows, err := service.PreviewRaceCSV(v.dbPath, raceID, path, mapping)
		return raceOutcome{rows: rows, err: err}
	}, func(outcome raceOutcome) {
		if outcome.err != nil {
			v.showError(outcome.err)
			v.finish()
			return
		}
		valid := 0
		for _, row := range outcome.rows {
			if row.Valid {
				valid++
			}
		}
		v.Message.SetText(v.cat.Tf("races.message.preview", valid,
			len(outcome.rows)-valid))
		dialog.NewConfirm(v.cat.T("races.import.confirm.title"),
			v.cat.Tf("races.import.confirm", valid),
			func(ok bool) {
				if ok {
					v.writeImport(raceID, path, mapping)
				}
			}, v.window).Show()
		v.finish()
	})
}

func (v *RacesView) writeImport(raceID, path, mapping string) {
	v.submit(func() raceOutcome {
		report, err := service.ImportRaceCSV(v.dbPath, raceID, path, mapping)
		return raceOutcome{result: report, err: err}
	}, func(outcome raceOutcome) {
		if outcome.err != nil {
			v.showError(outcome.err)
			v.finish()
			return
		}
		v.Message.SetText(v.cat.Tf("races.message.imported",
			outcome.result.Imported, len(outcome.result.Rejected)))
		v.classify()
	})
}

func (v *RacesView) showError(err error) {
	v.Message.SetText(v.cat.Tf("races.error", service.ErrorText(v.cat, err)))
}

// raceBarsLayout draws label/bar pairs without a chart dependency. The bar
// widths are fractions of the fastest bird, so the visual order matches the
// classification table.
type raceBarsLayout struct {
	fractions []float64
}

func (l *raceBarsLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(260, float32(l.rows(objects))*22)
}

func (l *raceBarsLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	rows := l.rows(objects)
	labelW := float32(118)
	rowH := float32(22)
	for i, object := range objects {
		row, col := i/2, i%2
		if rows == 1 {
			col = 0
		}
		y := float32(row) * rowH
		if col == 0 {
			object.Resize(fyne.NewSize(labelW, rowH))
			object.Move(fyne.NewPos(0, y))
			continue
		}
		fraction := 1.0
		if row < len(l.fractions) {
			fraction = l.fractions[row]
		}
		width := (size.Width - labelW - 4) * float32(fraction)
		if width < 0 {
			width = 0
		}
		object.Resize(fyne.NewSize(width, rowH-8))
		object.Move(fyne.NewPos(labelW+4, y+4))
	}
}

func (l *raceBarsLayout) rows(objects []fyne.CanvasObject) int {
	rows := len(objects) / 2
	if len(objects)%2 == 1 {
		rows++
	}
	if rows < 1 {
		rows = 1
	}
	return rows
}
