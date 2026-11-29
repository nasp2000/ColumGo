# Roadmap

Each phase ends with a demonstration on both targets, green tests and a
working executable. A phase is not closed because the code exists.

## Phase 0 — Technical proof (current)

- Go toolchain pinned in `go.mod`; dependency versions fixed in
  `go.sum` and verified by CI. No `vendor` directory.
- Window with the demo table on Windows amd64 and Raspberry Pi 4 arm64.
- `columgo-cli pdf` producing an A4 pedigree with embedded fonts, accents,
  logo and a photograph.
- SQLite created, migrated and backed up.
- Measurements: binary size, start-up time, OpenGL version, memory.
- Decisions recorded in [DECISIONS.md](DECISIONS.md).

Exit: the document prints on A4 on both targets and the window opens on both.

## Phase 1 — Foundation

Repository layers, data directory, migrations, logging, themes, navigation,
empty dashboard, backup and restore commands in the CLI, CI for both targets.

Exit: the application starts, creates the database, migrates and restores a
backup.

## Phase 2 — Birds

Loft and contacts, pigeon CRUD, ring validation, search and filters,
photographs and attachments, CSV import with a mapping preview.

Exit: five hundred birds registered and searchable, photograph on the record,
CSV export.

## Phase 3 — Genealogy, inbreeding and the document

Parent links with cycle detection, three to six generations, ancestors,
descendants, common ancestors, inbreeding coefficient with reference cases,
pedigree templates, preview and print, documents recorded in the database.

Exit: the fixture pedigree matches the reference layout and prints on A4.

## Phase 4 — Breeding

Seasons, planned pairs (which do not touch the records), active pairs, nests,
clutches, offspring, fertility report from recorded data only.

## Phase 5 — Races and reports

Races, trainings, entries, arrivals, speeds, configurable classification
profiles, CSV import of results, reports and charts.

## Phase 6 — Distribution

Portable Windows archive, Raspberry Pi package, user guide, recovery and
migration tests on a clean machine.

## Later

Teams and one-loft campaigns, calendar and reminders, diary, ring inventory,
vaccination certificates, QR codes, spreadsheet export, visual template
editor, synchronisation.
