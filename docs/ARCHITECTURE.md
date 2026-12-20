# Architecture

ColumGo is a modular monolith: one executable, one local database, four
layers with explicit dependencies.

## Layers

| Layer | Package | May import | Must not import |
|---|---|---|---|
| Domain | `internal/core/...` | standard library | `database/sql`, `fyne`, `internal/store`, `internal/doc`, `internal/ui`, `internal/platform` |
| Documents | `internal/doc` | domain, standard library, PDF library | `fyne`, `internal/store`, `internal/ui`, `internal/platform` |
| Persistence | `internal/store` | standard library, SQL driver | `fyne`, `internal/ui` |
| Application | `internal/service` | domain, store, doc, platform | `fyne` |
| Platform | `internal/platform` | standard library, `os/exec` | `fyne` |
| Interface | `internal/ui`, `cmd/columgo` | everything | — |
| Headless CLI | `cmd/columgo-cli` | domain, store, doc, platform | `fyne`, `internal/ui` |

The rules are enforced by `scripts/check-architecture.py` in CI. `cgo` exists
only in the graphical packages; the headless command line builds with
`CGO_ENABLED=0` for every target.

## Directory layout

```text
cmd/columgo/            window (Fyne)
cmd/columgo-cli/        headless: info, pdf, backup, restore, doctor, pigeon/loft/contact CRUD, pigeon sheet, safe removal, parent links, family tree, ancestors, descendants, common ancestors, inbreeding, pedigree templates, preview, print, document records, breeding seasons, active pairs, nests, clutches, offspring, fertility report, races, inscriptions, arrivals, classification and CSV results import
internal/core/          ring numbers, units, dates, inbreeding, pedigree, classification profiles
internal/doc/           layout model, PDF renderer, pedigree and race report composition, golden IR fixture
internal/store/         SQLite, numbered migrations, breeding seasons, pairs, nests, clutches, offspring, fertility report, races, entries, arrivals, classification, CSV results import, backup
internal/service/       race views, operations and A4 report rendering, shared by CLI and window
internal/ui/            Fyne screens, worker commands and simple charts
internal/platform/      data directory, open, print
internal/i18n/          catalogue loader
internal/demo/          synthetic data for the first screens
assets/                 fonts, templates, translations, icons (embedded)
scripts/                architecture, licence, link and wording guards,
                        Windows package builder and CI installer helper
```

## Documents

One layout model in millimetres describes a page. Two renderers consume it:

1. `doc.RenderPDF` writes the A4 sheet with embedded fonts.
2. The window draws the same model on a canvas for the preview (next phase).

`doc.Outline` gives a textual preview of that same tree for the headless
command line. `columgo-cli pombos pedigree --preview` only reads data; the
normal run renders the PDF, records it with `store.RecordDocument` and, with
`--print`, sends the recorded file to `platform.Print`. A printer failure never
removes the file or its record. `columgo-cli pombos documentos` lists them.

The model is a list of rectangles, text boxes, lines and images. Coordinates
are millimetres from the top-left corner of the page. A4 is 210 × 297 mm
(595 × 842 pt in the PDF).

Templates are JSON: generation count, box size, gaps, fonts, colours and
options. They carry no logic; the composition code turns a family tree into
the model. `doc.ParseTemplate` checks the schema, id, page and generation count
before a style reaches the renderer; `assets.TemplateNames` lists the embedded
set (`pedigree-3` and `pedigree-4`), which the CLI selects with `pdf --template`.

## Storage

- SQLite through a pure Go driver, one connection, foreign keys on.
- Numbered migrations in `internal/store/migrations`, applied in a
  transaction, tracked with `PRAGMA user_version`.
- `VACUUM INTO` for backups; the database is never copied while open.
- Generated PDFs live in a `documents/` folder beside the database. The
  `document` table keeps their kind, template, pigeon, checksum and settings.
- Wall mode is limited to local disks; the file must not live on a network
  share.

## Concurrency

The window never performs file or database work on its own goroutine. A
command goes to a worker through a channel and the result comes back as an
event, so a pedigree of six generations never freezes the interface.

## Platforms

Windows 10/11 amd64 and Linux arm64: the same build serves the Raspberry Pi 4
and the Raspberry Pi 5 with a 64-bit system.
Both jobs publish a fixed-manifest portable zip with the two executables and
[LEIA-ME.md](../LEIA-ME.md); data and preferences are always created in
`ColumGoData/` beside the binaries on first use, on every platform, with
nothing in the user's app-data folders. `scripts/package-portable.py` builds
and checks both archives: the Windows executable is verified to use the GUI
subsystem and to carry embedded resources, with toolchain runtime DLL imports
rejected; the arm64 executable is checked for an AArch64 ELF header and the
extracted zip is started on a clean home to confirm `ColumGoData/exports`. The
Debian package remains an optional, separately verified installation path.

## Quality gates

`gofmt`, `go vet`, `go test ./...`, the four guard scripts, and a build for
each platform. A red test blocks every artefact.
