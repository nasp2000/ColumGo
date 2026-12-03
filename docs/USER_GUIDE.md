# User guide

## What ColumGo does

ColumGo keeps a pigeon loft: the birds, their ancestry, the breeding seasons
and the race results, and turns them into A4 documents ready to print.

Everything runs on your computer. There is no account, no internet connection
and no background service.

## Where the data lives

The published zip archives carry an empty file named `columgo.portable` beside
the executables. On the first run that marker makes ColumGo create a
`ColumGoData/` folder in the same directory, so the application and its data
travel together on a USB stick. Nothing has to be configured.

If the marker is removed, the operating system selects a per-user directory:

- Windows: `%LOCALAPPDATA%\ColumGo`
- Linux / Raspberry Pi: `$XDG_DATA_HOME/columgo` (by default
  `~/.local/share/columgo`)

Inside the data directory you find `database/`, `media/`, `exports/`,
`backups/` and `logs/`. The SQLite database is `database/columgo.sqlite`;
photographs and other files are stored under `media/` and referenced from the
database. Put the marker back beside the executable to resume portable mode.

## Install on Windows

1. Download the `ColumGo-windows-amd64` artefact and extract the zip into a
   folder of your choice.
2. Double-click `ColumGo.exe`. No administrator rights are needed and no
   console window opens. The application icon is embedded in the executable and
   appears in Windows Explorer and on the taskbar.
3. `columgo-cli.exe` is the same program without a window. Run
   `columgo-cli.exe help` in a console to see its commands.

The zip also contains the Portuguese [LEIA-ME.md](../LEIA-ME.md), which covers
portable mode, backup, restore and A4 printing. Nothing is written outside the
data directory and no registry entries or services are created.

## Install on Raspberry Pi (arm64)

Use a 64-bit Raspberry Pi OS on a Pi 4 or Pi 5. The `ColumGo-linux-arm64-deb`
artefact contains `columgo_0.1.0+<sha8>_arm64.deb`:

```sh
sudo apt install ./columgo_0.1.0+<sha8>_arm64.deb
```

`apt` resolves the small set of graphics libraries the window needs. The
package installs:

- `/usr/bin/columgo` — the graphical application;
- `/usr/bin/columgo-cli` — the headless command line;
- the `columgo` desktop entry and its hicolor icons, so the application and its
  pigeon icon appear in the desktop menu;
- manual pages, readable with `man columgo` and `man columgo-cli`.

Start it from the desktop menu or with `columgo`. Remove it with
`sudo apt remove columgo`; the data directory is left untouched.

The separate `ColumGo-linux-arm64-zip` artefact holds the two executables, the
`columgo.portable` marker and the Portuguese readme, with no installer and no
`sudo`: extract it and run `./columgo` from that folder. The data directory is
created beside the binaries on the first run. CI checks this by extracting the
zip into a clean home, starting the CLI and confirming `ColumGoData/exports`.
The plain `ColumGo-linux-arm64` artefact keeps the two executables and a sample
PDF for direct use.

## First run and language

The window opens with seven tabs: dashboard, pigeons, breeding, races,
contacts, family tree and settings. The menu bar is grouped as **Ficheiro**,
**Ver**, **Dados**, **Documentos** and **Ajuda**; **Ver** hides or shows the
races tab and the sample loader. Portuguese (Portugal) and the light theme are
the defaults. In **Definições**, choose *English* to switch the whole
interface, including the documents, or *Escuro* to change the theme; both
choices are remembered. The same screen shows the data directory. **Dados >
Carregar amostras** loads the sample loft, family and contacts into the
database; the counters and tables then read those stored rows. It refuses to
run on a database that already holds records. The dashboard cards are
shortcuts: click a card to open the page it summarises.

Right-click a pigeon row to edit, archive, import a photo, print its pedigree
or open its family tree. The tree lists every stored ring on the left and the
chosen bird's generations on the right; drag a ring onto the tree to select it,
and the choice is stored for the next start.

## Generate a pedigree

1. Open **Documentos > Genealogia…** and choose a pigeon from the stored list.
2. Choose *Guardar PDF* to write the document, or *Imprimir* to send it to the
   printer.

The PDF is written to the `exports` folder of the data directory and is
already A4: 210 × 297 mm, white background, embedded fonts. Print it at 100 %
without "fit to page" scaling; the margins are part of the design.

The same document is available without a window:

```sh
columgo-cli pdf --out exports/pedigree.pdf --template pedigree-4 --generations 4
```

## Generate a flyer

The **Panfleto** window, opened from **Documentos > Panfleto…**, picks a stored
pigeon and offers *Guardar panfleto*, *Imprimir panfleto* and *Abrir panfleto*. The A4 sheet puts the pigeon's photo
in the top-left corner and the loft contacts in a smaller block in the
bottom-right corner. If no photo was imported, the box is outlined instead;
missing contacts are simply left out. The PDF is written to `exports/flyer.pdf`
and, like the pedigree, recorded beside the database so it appears in
`pombos documentos` as a `panfleto`.

Headlessly, the same document is generated with a declarative template:

```sh
columgo-cli pombos flyer --anilha ANILHA [--template flyer-a4] [--preview|--print] [--db path]
```

`--preview` lists the stored name, ring, details and contacts without writing
files. `--print` sends the saved A4 PDF to the printer. The only embedded flyer
template is `flyer-a4`; the command refuses a pedigree template or a template
name that is not a flyer.

## Headless MCP server

`columgo-mcp` exposes the same stored data and documents to any client that
speaks JSON-RPC 2.0 over stdin and stdout. It opens no window and adds no
dependency. Point it at an existing database; `--lang` selects `pt-PT` (the
default) or `en` for tool descriptions and error messages.

```sh
columgo-mcp --db path/to/data.sqlite [--lang en]
```

Write one JSON request per line and read one JSON answer per line. Discover the
catalogue with `tools/list`, then call a tool by name:

```json
{"jsonrpc":"2.0","id":1,"method":"tools/list"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"overview","arguments":{}}}
```

The tools include `overview`, `lofts_list`, `lofts_add`, `lofts_update`,
`lofts_delete`, `pigeons_list`, `pigeons_add`, `pigeons_update`,
`pigeons_parents`, `pigeons_import_csv`, `pigeons_export_csv`,
`contacts_list`, `contacts_add`, `contacts_update`, `contacts_delete`,
`family_tree`, `photo_import`, `documents_list`, `document_pedigree`,
`document_flyer`, `breeding_pairs`, `breeding_plan`, `breeding_activate`,
`breeding_clutches`, `breeding_record_clutch`, `breeding_register_offspring`,
`breeding_fertility`, `backup_bundle`, `restore_bundle`, `ui_manifest`,
`ui_audit` and `self_test`. `ui_manifest` lists every menu, separator, tab and
dashboard card; `ui_audit` checks that each option has its action and
translation. `self_test` runs the complete data path on a throwaway database
and returns one result per step. `tools/list` returns the declared arguments of each one;
rings, contact details and template names are ordinary strings, and
`photo_import` takes the image bytes in the `data_base64` argument. Document
tools generate and record the same A4 PDFs as the window and the CLI.

A rejected operation is a normal answer with `result.isError` and a translated
message; malformed requests use the standard JSON-RPC error codes. Batches are
accepted as a JSON array, and notifications (requests without an id) produce no
answer. The server does not bundle a client: any JSON-RPC client can drive it.

## Import a pigeon photo

1. In the pedigree tab, choose a pigeon from the stored list and press
   *Importar foto*.
2. Pick a JPEG or PNG file. A larger image is centre-cropped to a square and
   resized to 219 × 219 pixels, then stored as JPEG beside the database. An
   image smaller than the target is kept at its own size rather than enlarged.
3. Press *Guardar PDF* or *Imprimir*: the subject and every ancestor with a
   photo are drawn in their pedigree box.

The import is keyed by ring, so it always updates the bird selected in the
tab. Non-image files and files above 20 MB are rejected without changing the
record. The stored size prints at about 214 dpi in a 26 mm box and 299 dpi in
an 18.6 mm box, inside the 200–300 dpi target.

The same import and document are available without a window:

```sh
columgo-cli pombos foto --anilha ANILHA --ficheiro CAMINHO [--db path]
columgo-cli pombos pedigree --anilha ANILHA [--geracoes N]
columgo-cli pombos flyer --anilha ANILHA
```

## Contacts and family tree

The **Contactos** tab lists the stored address book; the search box filters by
name, team, phone or email. Fill the form and press
*Guardar* to add a contact, or select a row, press *Editar* and save to update
it. *Remover* deletes the selected contact; a contact referenced as a breeder,
owner or transfer party is kept so the records stay intact. A contact can be
bound to a loft through the *Pombal* selector; the pedigree footer reads the
loft's contacts, so their name, phone and email reach the A4 document. The
*Equipa* field names the fancier's team, and *Adicionar foto* stores a photo
that is shown beside the form when the contact is selected.

The same operations are available headlessly:

```sh
columgo-cli contactos list [--pombal loft] [--db path]
columgo-cli contactos add --nome NAME [--pombal loft] [--db path]
columgo-cli contactos edit --id ID [--nome name] [--pombal loft] [--db path]
columgo-cli contactos remove --id ID [--db path]
```

The **Árvore** tab lists every stored ring on the left and shows the chosen
bird's tree on the right, with a direction (ancestors or descendants) and 3 to
6 generations. Choose a bird in the list, or drag its ring onto the tree area;
the choice is stored and restored on the next start. The tree expands by
generation and the selected bird is shown above it. The same data is available with `columgo-cli pombos arvore --anilha ANILHA
--geracoes N --direcao asc|desc|ambas`.

## Import and export pigeons

**Dados > Importar pombos…** reads a CSV with the header
`ring,name,sex,birth_date,colour,pattern,strain,loft,sire,dam,notes`. Comma
or semicolon delimiters and a UTF-8 BOM are accepted. Existing rings are
updated, new rings are created, and a missing loft name creates that loft.
Parent rings may point to another loft; an unknown parent is counted and left
empty. **Dados > Exportar pombos…** writes the same layout.

The same import and export are available without a window:

```sh
columgo-cli pombos importar --ficheiro pombos.csv [--db caminho]
columgo-cli pombos exportar --ficheiro pombos.csv [--db caminho]
```

## Lofts and breeding

Every pigeon carries its loft and owner. In the pigeon form, choose the loft
from the list or press **Novo pombal…** to add an outside owner without leaving
the screen. Parents can belong to any loft. The **Reprodução** tab plans a pair
by choosing the cock, the hen and an optional season, then activates it with a
nest and start date. Select a pair to record clutches and hatch the listed
rings; the fertility line shows eggs, hatchlings and the hatch rate.

## Backup and restore

Use **Ficheiro > Cópia de segurança…** to write one zip with a consistent copy
of the SQLite database and every stored photograph. It is safe to take while
the window is open. **Ficheiro > Restaurar cópia…** validates the archive,
writes an automatic safety copy under `backups/`, then replaces the database
and merges the photographs; the window reloads the restored rows.

The same database backup is available without a window:

```sh
columgo-cli backup --db ~/.local/share/columgo/database/columgo.sqlite backups/backup.sqlite
```

Omit `--db` to use the default database of the current platform. The CLI
backup covers the database only; the menu bundle is the complete copy.
Attachments are ordinary files under `media/`, beside the database.

Restore validates the backup before writing anything, then replaces the
database. If a database already exists, its previous state is kept beside it
as `<database>.before-restore`; an invalid file leaves the target untouched.

```sh
columgo-cli restore --db ~/.local/share/columgo/database/columgo.sqlite backups/backup.sqlite
```

To move to a clean machine, create its data directory, restore the database
there and copy `media/` from the source into the same directory. `doctor`
reports the data paths, checks integrity and shows the age of the latest
backup, warning when it is more than a week old:

```sh
columgo-cli doctor
```

Keep a copy outside the computer, for example on a USB disk. The application
never uploads anything.

## Upgrades and migration

Schema changes travel with the executable as numbered SQL migrations. They are
applied automatically, one transaction at a time, the first time a newer
version opens an older database. `PRAGMA user_version` records the result, so
opening the same database again does not repeat them.

The v1 → v2 migration, for example, adds the loft link on contacts and a unique
index on the written ring number while keeping the existing rows. A v1 database
with duplicate rings cannot be migrated: the transaction is rolled back, the
database stays at v1 with its data intact, and you must correct the duplicates
before upgrading. Take a backup before installing a new version. Downgrading a
database is not supported.

CI covers these cases in an empty folder: restore with byte-checked
attachments, an empty database, a damaged attachment, migration with preserved
data, an empty v1 database and a rejected v1 database. The resulting
divergence report is published with each build.

## Offline use

ColumGo makes no network requests: no sign-in, telemetry, update check or
cloud sync. Fonts, document templates, translations and icons are embedded in
the executables, so a fresh machine works with Wi-Fi switched off. PDF
generation and printing use only local files and the local printer. The only
time data leaves the computer is when you deliberately copy a backup to a USB
disk or a network share.

## Printing tips

- Use A4 paper and 100 % scale.
- Black and white is supported; sex is marked by colour and by a label, so a
  monochrome print keeps the information.
- If the printer has narrow margins, print "borderless" or reduce the
  margins in the template instead of scaling the page.

## Keyboard

- `Ctrl+F` search (where available)
- `Esc` close a dialog
- `Ctrl+Q` quit
