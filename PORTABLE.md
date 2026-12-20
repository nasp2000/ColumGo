# ColumGo portable package

The archive contains the window (`ColumGo.exe` on Windows, `columgo` on
Raspberry Pi) and the command line (`columgo-cli.exe` / `columgo-cli`). There
is no installer, registry, service, account or internet connection. You can
copy the whole folder anywhere, including a USB drive.

## Start without administrator rights

On Windows, double-click `ColumGo.exe`: no elevation prompt appears and no
console window opens. On Linux, double-click `ColumGo.sh` or `ColumGo.desktop` to
launch the application without a command line, or run `./columgo` in a terminal.
To use the command line, open a terminal in the package folder and run
`columgo-cli.exe --help` or `./columgo-cli --help`.

## Data folder

Data and preferences always stay in `ColumGoData/`, in the same folder as the
executable, with no configuration: `database/` (SQLite), `media/`, `exports/`,
`backups/` and `logs/`. The window preferences (language, theme and simple
mode) are kept there too; nothing is written to the operating system's per-user
app-data folders. The package and its data travel together. Always close the
application before copying the database.

## Backup and restore

Use **File > Backup** to write a consistent copy of the database and
attachments. On the command line, use `columgo-cli backup <destination>` and
`columgo-cli restore <file>`. Restore extracts into a fresh folder first and
never replaces existing data without confirmation. Keep a copy off the machine.

## A4 printing

Documents are generated on A4 (595 x 842 pt) with embedded fonts. In
**Pedigree** use **Save PDF** or **Print**; in **Races** use **Generate report**.
The file is saved in `exports/` inside the data folder. Print at 100% scale,
without fitting to the page, to preserve the margins.
