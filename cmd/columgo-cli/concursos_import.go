// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/store"
)

// maxRaceResultCSV follows the project rule of limiting imported files by
// size. The type is checked by parsing the content, never by its extension.
const maxRaceResultCSV = 4 << 20

// concursosImportarCommand previews or applies a CSV of race results. Preview
// is the default; --gravar writes only rows that passed the preview.
func concursosImportarCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("concursos importar", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	raceFlag := fs.String("concurso", "", cat.T("cli.flag.concurso"))
	fileFlag := fs.String("ficheiro", "", cat.T("cli.flag.ficheiro"))
	mapFlag := fs.String("mapa", "", cat.T("cli.flag.mapa"))
	saveFlag := fs.Bool("gravar", false, cat.T("cli.flag.gravar"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.concursos"))
	}
	if strings.TrimSpace(*raceFlag) == "" {
		return errors.New(cat.T("cli.concursos.race.required"))
	}
	if strings.TrimSpace(*fileFlag) == "" {
		return errors.New(cat.T("cli.concursos.import.file.required"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	race, err := findRaceForCommand(s, *raceFlag, cat)
	if err != nil {
		return err
	}
	raw, err := readRaceResultFile(*fileFlag, cat)
	if err != nil {
		return err
	}
	sheet, err := store.ParseCSV(bytes.NewReader(raw))
	if err != nil {
		var rejection *store.Error
		if errors.As(err, &rejection) {
			return storeError(cat, err)
		}
		return errors.New(cat.Tf("cli.concursos.import.parse.failed", *fileFlag))
	}
	mapping := store.SuggestRaceResultMapping(sheet.Header)
	if strings.TrimSpace(*mapFlag) != "" {
		mapping, err = store.ParseRaceResultMapping(*mapFlag, mapping, len(sheet.Header))
		if err != nil {
			return storeError(cat, err)
		}
	}
	req := store.RaceResultRequest{RaceID: race.ID, Sheet: *sheet, Mapping: mapping}
	rows, err := s.PreviewRaceResults(req)
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.concursos.import.preview.header"), race.Name, len(rows))
	valid := 0
	for _, row := range rows {
		if row.Valid {
			valid++
		}
		printRaceResultRow(out, cat, row.Line, row.Ring, row.ArrivalAt,
			row.FlightS, row.SpeedMMin, row.Status, row.Issues)
	}
	if !*saveFlag {
		fmt.Fprintf(out, cat.T("cli.concursos.import.preview.count"), valid, len(rows)-valid)
		fmt.Fprint(out, cat.T("cli.concursos.import.preview.hint"))
		return nil
	}
	report, err := s.ImportRaceResults(req)
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.concursos.import.report.count"),
		report.Imported, len(report.Rejected), report.Total)
	return nil
}

// printRaceResultRow shows one validated row and its rejection reasons, if
// any. The same layout is used for preview and for a committed import.
func printRaceResultRow(out io.Writer, cat *i18n.Catalog, line int, ring, arrival string,
	flight int, speed float64, status string, issues []store.ImportIssue) {
	fmt.Fprintf(out, cat.T("cli.concursos.import.preview.row"),
		line, ring, arrival, flight, speed, status)
	for _, issue := range issues {
		fmt.Fprintf(out, cat.T("cli.concursos.import.issue"), issue.Text(cat))
	}
}

func readRaceResultFile(path string, cat *i18n.Catalog) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New(cat.Tf("cli.concursos.import.file.unreadable", path))
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxRaceResultCSV+1))
	if err != nil {
		return nil, errors.New(cat.Tf("cli.concursos.import.file.unreadable", path))
	}
	if len(data) > maxRaceResultCSV {
		return nil, errors.New(cat.T("cli.concursos.import.file.large"))
	}
	if !utf8.Valid(data) {
		return nil, errors.New(cat.T("cli.concursos.import.file.invalid"))
	}
	return data, nil
}
