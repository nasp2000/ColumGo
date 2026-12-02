# Changelog

All notable changes to ColumGo are recorded here. The format follows
Keep a Changelog and the project uses semantic versioning.

## [Unreleased]

### Added

- Schema migration 0005 for the D17 pedigree metadata: optional origin country
  and text parent origins (`sire_origin`, `dam_origin`), plus
  catalogue-controlled phenotype fields (`race`, `eyes`, `feather`, `wing`,
  `aspect`). A linked parent is the single source of its origin, and an
  unknown phenotype code is rejected instead of stored.
- Portable Windows archive from a green CI run: `ColumGo.exe`,
  `columgo-cli.exe` and a Portuguese `LEIA-ME.md` in a fixed-manifest zip,
  with checks for forbidden toolchain DLLs, the GUI subsystem, embedded
  resources and the archive contents.
- Native arm64 Debian package built by CI from the Linux executables: fixed
  payload and metadata, lintian check, installation test in a clean root, and
  publication as its own artefact. The graphical build uses a position-independent
  executable so the package stays free of hardening warnings.
- Automated clean-machine restore and migration tests: backups restore into an
  empty folder with byte-checked attachments, a v1 database migrates to the
  current schema with its data intact, and a divergence report is published by
  CI.
- Desktop entry icons installed with the Debian package: `Icon=columgo` resolves
  to committed hicolor PNG sizes and an SVG, verified against the source icons
  in the package and in the installed tree. Complete user guide covering both
  installers, backup and restore on a clean machine, migrations and offline use.

## [0.1.0] — 2026-11-28

First public source drop.

### Added

- Repository layout: `cmd/columgo` (graphical), `cmd/columgo-cli` (headless),
  `internal/core`, `internal/doc`, `internal/store`, `internal/i18n`.
- Domain: ring number parsing, distance and speed units with documented
  canonical units, date precision, inbreeding and relationship coefficients
  (tabular method, with reference cases), pedigree completeness.
- Document engine: millimetre layout model, PDF renderer with embedded fonts,
  four generation pedigree template producing A4 (595×842 pt).
- Persistence: SQLite in pure Go, numbered migrations, foreign keys,
  integrity check and consistent backup.
- Interface: window, icon, navigation, pigeon table, settings with language
  selection (Portuguese default, English option).
- Portuguese and English catalogues for every visible string.
- Continuous integration: formatting, vet, tests, architecture guards,
  licence headers, link check, Windows amd64 and Linux arm64 builds.
- Windows: one self-contained `ColumGo.exe` (no DLL beside it, no console),
  with the pigeon icon and a per-monitor DPI manifest; the build fails if the
  executable starts importing a toolchain runtime.
