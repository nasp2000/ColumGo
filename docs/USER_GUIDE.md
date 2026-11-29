# User guide

## What ColumGo does

ColumGo keeps a pigeon loft: the birds, their ancestry, the breeding seasons
and the race results, and turns them into A4 documents ready to print.

Everything runs on your computer. There is no account and no internet
connection is used.

## Where the data lives

By default the data directory is created by the operating system:

- Windows: `%LOCALAPPDATA%\ColumGo`
- Linux / Raspberry Pi: `~/.local/share/columgo`

Inside it you find `database/`, `media/`, `exports/`, `backups/` and `logs/`.

To carry the application and its data on a USB stick, copy the executable and
create an empty file named `columgo.portable` next to it. The data then lives
in `ColumGoData/` beside the executable.

## Windows package

The Windows download is a zip with `ColumGo.exe`, `columgo-cli.exe` and a
Portuguese [LEIA-ME.md](../LEIA-ME.md). Extract it to a folder and start
`ColumGo.exe`; no administrator rights are needed. The readme explains the
data directory, portable mode, backup and restore, and A4 printing.

## Raspberry Pi package

The 64-bit Raspberry Pi download is a `.deb` package. Install it with
`sudo apt install ./columgo_0.1.0+<sha8>_arm64.deb`. It places `columgo` and
`columgo-cli` in `/usr/bin` and adds a desktop entry and manual pages. To run
without installing, use the separate `ColumGo-linux-arm64` artefact and start
the executables from the extracted folder.

## Language

Portuguese (Portugal) is the default. Open **Definições → Idioma** and choose
*English* to switch the whole interface, including the documents. The choice
is remembered.

## Generate a pedigree

1. Open the **Genealogia** tab.
2. Choose *Guardar PDF* to write the document, or *Imprimir* to send it to the
   printer.

The PDF is written to the `exports` folder of the data directory and is
already A4: 210 × 297 mm, white background, embedded fonts. Print it at 100 %
without "fit to page" scaling; the margins are part of the design.

## Backups

The **Definições → Backup** screen writes a consistent copy of the database
and the media into a single archive. Restore always writes to a new folder
first; existing data is never overwritten without confirmation.

Keep a copy outside the computer (USB disk or network drive). The automatic
backup warns when the last copy is more than a week old.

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
