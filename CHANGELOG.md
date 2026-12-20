# Changelog

All notable changes to ColumGo are recorded here. The format follows
Keep a Changelog and the project uses semantic versioning.

## [Unreleased]

### Added

- Loft profile (name and contacts, optional PNG/JPEG logo) stored once and
  printed in document headers, with bounded logo import.
- Health and vaccine records per pigeon with A4 health certificate, plus
  printable A4 nest cards for a breeding pair and its clutches.
- MCP tools for health records/certificate, nest cards, loft profile and logo,
  covered by JSON-RPC tests.
- Pedigree documents now shade a repeated ancestor so linebreeding is visible
  on the printed tree.
- MCP tools for the consanguinity calculator, pigeon colour calculator,
  pedigree PNG export and custom sale line, covered by JSON-RPC tests.
- Pedigree image export as PNG from the Pedigree screen, using the same A4
  layout as the PDF.
- Monochrome `pedigree-4-mono` template and a Black and white switch in the
  Pedigree screen for both PDF and image output.
- Optional custom sale/auction line in Settings, printed in the pedigree and
  flyer footers when filled.
- Family tree header now lists the shared ancestors behind the stored COI, or
  states that none are recorded.
- Consanguinity calculator window with two three-generation sides: prefilled
  from a registered pigeon or typed by hand, name matching ignores case,
  accents and repeated spaces, and the result shows the expected offspring
  COI and shared ancestors. Available from Data and from a pigeon's context
  menu.
- Colour inheritance calculator for a pair: sex-linked base colour (ash red,
  blue, brown), visible or hidden pattern (dark check, check, bar, barless)
  and spread, with possible offspring colours and percentages.
- Help paragraphs use the first word in bold separated by one blank line.
- Sample mode in Settings loads 60 example pigeons with photos, a complete
  family tree, breeders, pairs and offspring for trying every screen; the
  samples are ordinary rows that can be edited.

### Changed

- Windows portable archive renamed to carry the architecture in its name
  (`ColumGo-windows-x64-<version>.zip`).
- Linux portable packages include `ColumGo.sh` and `ColumGo.desktop`
  double-click launchers beside the executables.

## [1.0.0] — 2026-12-20

First public release: portable Windows amd64, Linux x86-64 and Linux arm64 archives.

### Added

- Pedigree and flyer A4 documents with live preview, owner(s) and loft in the
  bottom footer, contacts selection, template generations and record history.
- Interactive family tree with automatic parent/child links, ancestors,
  descendants, COI, manual card dragging, flyer preview on Load and a visible
  drag hint. Changes to pigeons refresh the dashboard, breeding and tree tabs.
- Editable sire and dam fields: pick an existing bird or type the name of an
  unlinked parent; the assistant surface accepts the same free-text origins.
- Contact context menu (edit, add/replace photo, remove) and pigeon context
  menu (edit, photo, pedigree, tree, archive, delete, clear with backup).
- Auto-sized table columns across pigeons, contacts, breeding and races; larger
  file dialogs; explorer screenshots and a centred About dialog with repository
  link, version and MIT licence. GitHub entry removed from Help.
- Master details, schema migration 0005 for D17 pedigree metadata (origin
  country, free-text parent origins and catalogue-controlled phenotype fields).
- Headless CLI commands for pigeon sheets, safe removal, parent links, family
  trees, ancestors/descendants, common ancestors, inbreeding, pedigree and
  flyer templates, preview/print, breeding, clutches, offspring, fertility,
  races, arrivals, classification and CSV race results.
- MCP JSON-RPC 2.0 server over stdio with explicit tool catalogue, input
  schemas, translated errors, UI audit/self-test, photo import, flyer
  generations/contacts options and free-text parent origins.
- Portable Windows amd64, Linux x86-64 and Linux arm64 archives with fixed manifests,
  data and preferences always in `ColumGoData/` beside the executable and no
  marker or installer. `PORTABLE.md` travels in every archive.
- Automated clean-machine restore and migration tests, cross-platform CI,
  footprint guard, race tests, vulnerability scan and fuzzing of CSV and photo
  inputs.

- Dashboard photo slideshow with previous/next arrows, caption and counter;
  clicking a pigeon photo opens its pedigree. Photos are listed as metadata and
  loaded one at a time, so large galleries stay responsive.
- Stored photos keep a 897 px print-quality master; PDFs shrink each photo to
  its printed box density and embed it as JPEG, keeping print sharpness while
  keeping flyers and large pedigrees compact.
- Flyer text uses readable A4 sizes: 10 pt details and ring, 9 pt contacts and
  footer, with a wider contact block and larger tree labels.
- Polished About and Help dialogs: left-aligned About text inside the box, Help
  paragraphs separated by one blank line with the first word in bold, and the
  print command fixed with localized error messages.

### Changed

- Data folder resolves from the executable location on every platform; no
  files are written to `%LOCALAPPDATA%`, `%APPDATA%` or XDG user folders.
- Photos, backups, archives and stored paths are bounded and confined: image
  headers are checked before decoding, restore rejects oversized/duplicate/
  traversal zip entries, and tampered database paths cannot escape the data
  folder.
- Documentation, README, developer guide and package readme are in English;
  README includes an English-interface screenshot of the family tree.

### Initial source drop (2026-11-28)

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
