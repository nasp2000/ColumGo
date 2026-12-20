# ColumGo

**Pedigree and Racing pigeon management for the desktop, with printable A4
documents.**

ColumGo is a local, portable desktop application for managing a racing pigeon
loft: birds, lofts, ancestry, contacts, breeding seasons, races and printable
A4 documents. It runs on Windows 10/11 (amd64) and on Raspberry Pi 4/5 with a
64-bit Raspberry Pi OS, works completely offline, and stores every byte in a
`ColumGoData/` folder beside the executable.

![ColumGo pigeon management window](docs/images/columgo.png)

## Highlights

- **Local and private.** No account, telemetry, network requests, background
  service or installer. Data lives in a folder you can copy to a USB stick.
- **Portable by default.** Data and preferences stay in `ColumGoData/` beside
  the executable on Windows and Raspberry Pi; nothing is written to the
  operating system's per-user app-data folders.
- **Real loft management.** Pigeons, lofts, contacts, breeding pairs, nests,
  clutches, offspring, fertility reports, races, arrivals and classifications.
- **Automatic genealogy.** The family tree is derived from the stored parent
  links, with ancestor, descendant or combined views of up to six generations
  and inbreeding coefficient (COI).
- **A4 documents.** The same millimetre layout model feeds on-screen previews
  and the PDF writer. Pedigrees and flyers are A4 (595 x 842 pt) with embedded
  DejaVu fonts and correct Portuguese accents.
- **Portuguese first, English ready.** The interface defaults to Portuguese
  (Portugal) and includes an English option in Settings.
- **Headless tools.** `columgo-cli` automates imports, exports, backups and
  document generation; `columgo-mcp` exposes the same data to MCP assistants.

## Features

### Pigeons and lofts

- Store ring, name, sex, loft, birth date, colour, pattern, strain and notes.
- Import a photograph per pigeon; images are resized to 219 x 219 px and
  stored as JPEG beside the database.
- Link the sire and dam by choosing an existing bird, or type the name of a
  parent that is not registered in the loft.
- Right-click a pigeon row to edit, import a photo, print the pedigree, open
  the family tree, archive, delete or clear the list with double confirmation
  and an automatic backup.
- Create lofts and owners directly from the pigeon form; search by ring, name
  or breeder; changes refresh the dashboard, breeding, tree and other views.
- Sample mode in Settings loads 60 example pigeons with photos, a complete
  family tree, breeders, pairs and offspring so every screen can be tried
  before real birds are entered; the samples are ordinary rows that can be
  edited, and switching the option off clears them again.

### Contacts

- Keep breeders, teams, roles, phone numbers, email addresses, loft links and
  photographs.
- Right-click a contact name to edit, add or replace the photo and remove the
  record when it is not referenced by history.

### Breeding

- Plan pairs per season, activate nests with start dates, record clutches and
  register offspring by ring.
- Offspring are linked to their parents automatically; view active pairs and
  the fertility report.

### Races

- Create races and training sessions with distance, liberation and arrival
  details.
- Enter pigeons, record arrival times, classify results and preview CSV
  results before importing them.

### Family tree

- Explore ancestors, descendants or both up to six generations.
- Drag the bird cards with the mouse to arrange the tree; manual positions are
  kept while the same subject is selected.
- The Load button renders the A4 flyer preview for the selected bird and
  generation window.
- The tree and COI are calculated from the links stored in the database.

### A4 documents

- **Pedigree:** 3 to 6 generations, optional preview, PDF save and printing
  through the operating system, with the same layout on Windows and Raspberry
  Pi.
- **Flyer:** choose the pigeon, tree generations and contacts, preview the
  sheet, then save, print or open the PDF. The bottom left shows the owner(s)
  and loft.
- Generated files are written to `ColumGoData/exports/` and recorded with
  identity, checksum and settings in the database.
- Embedded DejaVu fonts cover `ç ã õ á é í ó ú â ê ô à` and every document is
  checked by a glyph-coverage test.

### Data, backup and security

- SQLite database plus `media/`, `exports/`, `backups/` and `logs/` inside
  `ColumGoData/` beside the executable.
- Backup bundles are portable zip archives containing a consistent database
  copy and stored photographs. Restore validates the database and archive
  limits before replacing anything and writes a safety copy first.
- CSV import/export for pigeons and race results, with preview and mapping.
- Preferences (language, light/dark theme and simple mode) stay in the data
  folder. Simple mode hides advanced tabs and menus to save memory on machines
  with little RAM.
- No network requests, accounts, telemetry or background services.

## Download and run

CI publishes fixed-manifest portable archives for each supported target. No
installer, administrator rights or registry entries are used.

### Windows 10/11 (amd64)

Download `ColumGo-windows-x64-<version>.zip`, extract it into a folder of your
choice, and double-click `ColumGo.exe`. The archive contains:

- `ColumGo.exe` — the graphical application (single executable, embedded
  resources, no console window);
- `columgo-cli.exe` — the headless command line;
- `PORTABLE.md` — the guide included in the package.

The first run creates `ColumGoData/` beside the executables. Keep the folder
writable (avoid `C:\Program Files`).

### Raspberry Pi 4/5 (arm64)

Use a 64-bit Raspberry Pi OS. Download `ColumGo-linux-arm64-<version>.zip`
and extract it into a folder. Start the application by double-clicking
`ColumGo.sh` or `ColumGo.desktop`, or run `./columgo` in a terminal;
`columgo-cli` sits beside it and needs no root. The first run creates
`ColumGoData/` beside the binaries. Raspberry Pi 4 and Raspberry Pi 5 share the
same arm64 build.

### Linux (x86-64)

Download `ColumGo-linux-x64-<version>.zip` and extract it into a folder. Start
the application by double-clicking `ColumGo.sh` or `ColumGo.desktop`, or run
`./columgo` in a terminal; `columgo-cli` sits beside it. The first run creates
`ColumGoData/` beside the binaries.

Only the Windows amd64, Linux x86-64 and Linux arm64 portable archives are
published.

## Command line

`columgo-cli` offers the same core operations without a window:

```sh
columgo-cli version
columgo-cli info
columgo-cli doctor
columgo-cli pombos list [--query texto] [--pombal nome] [--sexo M|F|?]
columgo-cli pombos add --anilha ANILHA --pombal POMBAL [--nome nome] [--sexo M|F|?]
columgo-cli pombos foto --anilha ANILHA --ficheiro CAMINHO
columgo-cli pombos arvore --anilha ANILHA [--geracoes 4] [--direcao asc|desc|ambas]
columgo-cli pombos pedigree --anilha ANILHA --template pedigree-4 --preview
columgo-cli pombos flyer --anilha ANILHA --template flyer-a4 --preview
columgo-cli concursos importar --concurso ID --ficheiro resultados.csv --mapa anilha=1,chegada=2
columgo-cli backup [--db caminho] destino.zip
columgo-cli restore [--db caminho] destino.zip
columgo-cli pdf --demo
```

Run `columgo-cli help` (or `--help` on any subcommand) for the full command
catalogue. Headless binaries build with `CGO_ENABLED=0`.

## MCP server

`columgo-mcp` speaks JSON-RPC 2.0 over standard input/output and exposes the
same operations to MCP-capable assistants:

```sh
columgo-mcp --db path/to/columgo.sqlite [--lang en]
```

The server registers tools for overview, pigeons, lofts, contacts, breeding,
races, family tree, documents, photo import, CSV import/export, backups and
self-test/UI audit. It makes no network requests.

## Build from source

Requirements:

- Go 1.27.5 or newer (the exact toolchain is pinned in `go.mod`);
- on Debian, Ubuntu or Raspberry Pi OS, the graphical build needs:

```sh
sudo apt-get install -y libgl1-mesa-dev libegl1-mesa-dev xorg-dev \
  libxkbcommon-dev libwayland-dev wayland-protocols
```

Build the three programs:

```sh
go build -trimpath -o dist/columgo ./cmd/columgo
CGO_ENABLED=0 go build -trimpath -o dist/columgo-cli ./cmd/columgo-cli
CGO_ENABLED=0 go build -trimpath -o dist/columgo-mcp ./cmd/columgo-mcp
```

Run the checks:

```sh
gofmt -l .
go vet ./...
go test ./... -count=1
python3 scripts/check-architecture.py
python3 scripts/check-headers.py
python3 scripts/check-links.py
python3 scripts/check-neutral.py
python3 scripts/package-portable.py --self-test
```

`Makefile` wraps the common targets (`make check`, `make build`, `make cli`,
`make pdf`). Cross-compilation of the Windows executable needs
`gcc-mingw-w64-x86-64` and `binutils-mingw-w64-x86-64`; the Windows image is
checked for forbidden toolchain DLLs, the GUI subsystem and embedded resources.

## Data layout

```text
ColumGoData/                 beside the executable
├── database/                SQLite database and media attachments
├── exports/                 generated documents and sample PDFs
├── backups/                 manual and pre-clear safety copies
└── logs/                    application logs
```

The database is `database/columgo.sqlite`; the same folder holds attachments
and preferences. Closing the application before copying the folder keeps the
copy consistent.

## Project layout

```text
cmd/columgo/                 Fyne desktop window
cmd/columgo-cli/             headless command line
cmd/columgo-mcp/             JSON-RPC 2.0 MCP server
internal/core/               pure domain: rings, units, dates, COI, photo geometry
internal/doc/                millimetre layout model, PDF writer and raster preview
internal/store/              SQLite persistence, migrations, import/export, backups
internal/service/            application services and document orchestration
internal/i18n/               translation catalogue and consistency checks
internal/ui/                 reusable Fyne screens used by the desktop app
internal/platform/           OS integration: data folder, opening and printing
assets/                      templates, i18n catalogues, fonts and icons
scripts/                     guards, packaging and measurement tools
docs/                        architecture, decisions, user guide and test plan
```

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for dependency rules and
[docs/DECISIONS.md](docs/DECISIONS.md) for the architectural decisions.

## Documentation

- [User guide](docs/USER_GUIDE.md) — first run, features, CLI, MCP and A4
  documents.
- [Portable package guide](PORTABLE.md) — the readme included in every zip.
- [Architecture](docs/ARCHITECTURE.md) — layers, dependency rules and CI.
- [Decisions](docs/DECISIONS.md) — why each dependency and design choice
  exists.
- [Data model](docs/DATA_MODEL.md) — tables, pedigree metadata and migrations.
- [Test plan](docs/TEST_PLAN.md) and [Measurements](docs/MEASUREMENTS.md) —
  coverage strategy, memory budgets and startup figures.
- [Roadmap](docs/ROADMAP.md) and [Changelog](CHANGELOG.md) — planned work and
  release history.
- [Release checklist](docs/RELEASE_CHECKLIST.md) — gates before a public
  release.
- [Contributing](CONTRIBUTING.md), [Code of Conduct](CODE_OF_CONDUCT.md) and
  [Security policy](SECURITY.md).

## Licence

ColumGo is free and open-source software released under the
[MIT License](LICENSE).

Third-party dependencies, the embedded DejaVu fonts and other assets keep
their own licences as recorded in `go.mod`, `go.sum` and the corresponding
upstream notices.
