# Decisions

Short records of the choices that shape the code. Each one lists the reason
and, where relevant, the alternative that was rejected.

## D1 — Go, single module

The application, the storage layer, the document engine and the headless tool
live in one Go module. Go cross-compiles the non-graphical packages without a
C toolchain, which is what makes a Windows and an ARM build practical from
one repository.

## D2 — Fyne for the window

Fyne provides tables, forms and dialogs that would take months to rebuild.
The cost is cgo and an OpenGL context, confined to `cmd/columgo` and
`internal/ui`.

Rejected: a local web interface (needs a browser, which breaks the "one
executable" promise), embedded web views (system component on Windows), and
lower-level toolkits without a widget library.

## D3 — Pure Go SQLite

`modernc.org/sqlite` compiles SQLite from Go and needs no C compiler, so the
domain, the storage layer and the command line build with `CGO_ENABLED=0` on
every target. The C driver was rejected because it would put cgo in the core.

## D4 — Pure Go PDF

`github.com/signintech/gopdf` writes A4 pages with embedded TrueType fonts,
images, lines and rectangles, and needs no system library. A native PDF stack
(cairo, poppler) would break the portable build.

## D5 — One layout model, two renderers

Documents are described in millimetres and rendered to PDF; the same model
feeds the on-screen preview. There is no PDF rasteriser in the application, so
the preview cannot drift from the printed sheet. The preview draws with
`golang.org/x/image`, already in the Fyne dependency graph, using the same
embedded DejaVu fonts as the PDF.

## D6 — Declarative templates

Templates are JSON with geometry, fonts, colours and feature switches. The
composition code owns the pedigree logic. V1 ships two fixed, embedded pedigree
templates (`pedigree-3` and `pedigree-4`); both are parsed and validated before
use, and the generation count comes from the template unless a caller overrides
it. A visual template editor is a later product; the file format is stable
enough to support one.

## D7 — Generated documents are recorded

A generated pedigree is written once, into a `documents/` folder next to the
database, and recorded in the `document` table with its SHA-256 and the
template settings. Preview only reads data. Printing uses the recorded file,
so a failed printer leaves a usable document behind.

## D8 — cgo only in the window

Everything that touches data, documents or the command line builds without
cgo. This keeps CI simple and lets the same code run on a headless Raspberry
Pi over SSH.

## D9 — Portable by default

Resources embedded, no installer, no registry, no service. Both published zips
carry an empty `columgo.portable` marker beside the executables, so the first
run creates `ColumGoData/` there and no setup step is needed. Without the
marker the system data directory is used. The Debian arm64 package is a
separate convenience for users who want desktop integration; the portable zip
is the distribution with no installation at all.

## D10 — SQLite settings for safety

Foreign keys on, `synchronous=FULL`, a busy timeout, wall mode on local disks
only. A power cut may lose the last transaction but must not corrupt the file.

## D11 — Portuguese first, English alongside

Portuguese (Portugal) is the default language; English is a first-class
catalogue. Every visible string comes from the catalogue, so adding a
language is a file, not a refactor.

## D12 — A4 with embedded fonts

The pedigree is A4 (595 × 842 pt) with DejaVu fonts inside the PDF, so the
Windows build and the Raspberry Pi build print the same glyphs, accents
included.

## D13 — No external services

No account, no telemetry, no network call in normal use. Integrations, when
they exist, will be interfaces with an explicit user action and a documented
source.

## D14 — PDF reader in tests only

`github.com/pdfcpu/pdfcpu` (Apache-2.0) parses the generated A4 file in test
code to check page count, dimensions and structure with an implementation
independent of the writer. It is imported only by `_test.go`, so it adds
nothing to the shipped executables. Version v0.9.1 was chosen because newer
releases force upgrades of `golang.org/x/text` and `golang.org/x/image`, which
the window also uses; a test dependency should not move the shared graph.

## D15 — Debian package as a CI artefact

The optional `.deb` for Raspberry Pi 4/5 is assembled on the arm64 CI worker
from the same two binaries as the portable artefact. A small Python script
writes the ar/control/data members with a fixed manifest, the commit-derived
version, the `arm64` architecture and checksums; CI then runs lintian and
unpacks the package into an empty root to check the installed files and run the
headless tool. Rejected: building on the board (slow and not repeatable) and
adding a mandatory installer (the portable binaries stay the default). The
static headless binary keeps `CGO_ENABLED=0`; one narrow lintian override
records that deliberate choice. The desktop entry names `Icon=columgo` and the
committed hicolor icons are installed from `assets/icons`, so the menu icon
resolves on a fresh system without downloads or icon generation at build time.

## D16 — MCP over stdio with the standard library

The headless server speaks JSON-RPC 2.0 on stdin/stdout and dispatches only
tools that are registered explicitly with a declared argument schema. Every
handler calls `internal/service`, so the protocol layer owns no storage, PDF
or toolkit code and builds with `CGO_ENABLED=0`. The transport is one JSON
value per line; batches and notifications follow the JSON-RPC rules, and tool
failures are returned as `isError` content with catalogue text rather than raw
store keys.

Rejected: adding an MCP SDK dependency (the protocol subset used here needs no
third-party code, and the project keeps its dependency graph small), and
embedding an HTTP server (stdio works over SSH on the Pi and needs no port or
network configuration). A client is deliberately not bundled: the CLI and the
window remain the built-in interfaces, while any JSON-RPC client can use the
same tools.

## D17 — Pedigree legacy metadata: origin and phenotype

Evidence: static REA T50 dossiers
(`/home/nasp/Code/rea-work/damoen/demoen/dossier-demoen.md`,
`/home/nasp/Code/rea-work/damoen/setup/dossier-setup.md`), the T55 proposal
(`/home/nasp/Code/rea-work/T55-pedigree-columgo.md`), and the decision fixture
`docs/reference/pedigree-legacy-fixture.csv` (6 rows: 3 linked, 3 text-only;
every value mapped to a current destination or marked pending). The legacy FoxPro
DBF headers inspected by T55 show `PAIS`, `PAIS_PAI`, `PAIS_MAE` in
`pombo.DBF`/`ninho.DBF`, free-text `PAI`/`MAE`, phenotype tables
`RACAS/CORES/OLHOS/PENAS/ASAS/ASPEC/CONST/SITUAC`, and a flattened pedigree
table `bkped.dbf`.

Decision:

- **Origin country is optional per pigeon.** It records where the bird comes
  from, distinct from ring country (`ring_country`) and loft country
  (`loft.country`). When a parent is a linked pigeon record, its origin is
  derived from that record; no duplicated source of truth.
- **`sire_origin` and `dam_origin` are optional text fields only when no linked
  bird exists.** If `sire_id`/`dam_id` is present, the origin is derived from the
  linked record and the text origin field is not used. Unknown parents remain
  empty links, never placeholder birds, consistent with D3/DATA_MODEL "Unknown
  parents are empty links, not placeholder rows".
- **Phenotype uses catalogue-controlled values.** Race, colour, eyes, feather,
  wing, aspect/constitution and status map to i18n/catalogue lists, not imported
  legacy lookup tables. Legacy free text that cannot be mapped is preserved in
  `notes` with its original field name; it is not silently dropped.

Rejected alternatives:

- Flattened pedigree table (`bkped.dbf` shape) or race results inside the pigeon
  row (`PROVA1..8`): duplicates normalised data and conflicts with immutable
  race history (`DATA_MODEL` race results rule).
- Placeholder bird records for unknown parents: creates false identity and
  breaks pedigree integrity/COI assumptions.
- Importing legacy DBF lookup tables as product tables: couples the model to a
  FoxPro artefact and bypasses i18n/catalogue control.
- Network/installer/runtime artefacts from the inspected installers: out of
  scope, not product behaviour evidence.
