# ColumGo

**Racing pigeon management for the desktop, with printable A4 documents at its
centre.**

ColumGo keeps the loft, the birds, their ancestry, the breeding seasons and
the race results in a local database, and turns them into print-ready A4
sheets: pedigrees, certificates and records.

- **Offline.** No account, no subscription, no telemetry, no network calls.
- **Portable.** Fixed-manifest archives per platform, no installer and no
  administrator rights. Each archive carries `columgo.portable`, so the data is
  created beside the executable and travels with it.
- **Portuguese first.** The interface ships in Portuguese (Portugal) with an
  English option, and so do the documents.
- **Honest numbers.** Speeds are metres per minute from metres and minutes;
  inbreeding is reported with the completeness of the pedigree that produced
  it.
- **Your data.** SQLite plus a media folder in a directory you can copy,
  export and back up.

## Status

Early development. The repository contains the domain, the storage layer, the
document engine and a first window; the roadmap lives in
[docs/ROADMAP.md](docs/ROADMAP.md).

## Build

Go 1.27 or newer.

```bash
go build ./...
go test ./...

# window (needs OpenGL and X11 headers on Linux)
go build -o dist/columgo ./cmd/columgo

# command line only, no cgo
CGO_ENABLED=0 go build -o dist/columgo-cli ./cmd/columgo-cli
```

Generate the sample pedigree:

```bash
./dist/columgo-cli pdf --out pedigree.pdf
```

On Debian, Ubuntu or Raspberry Pi OS the graphical build needs:

```bash
sudo apt install libgl1-mesa-dev libegl1-mesa-dev xorg-dev libxkbcommon-dev \
  libwayland-dev wayland-protocols
```

## Platforms

Windows 10/11 (amd64) and Raspberry Pi 4 and Raspberry Pi 5 with a 64-bit
system (arm64). The same build runs on both boards.

## Windows

CI publishes `ColumGo-windows-amd64-<sha8>.zip` with `ColumGo.exe`,
`columgo-cli.exe`, the empty `columgo.portable` marker and a Portuguese
[LEIA-ME.md](LEIA-ME.md) at the root of the archive. Copy the extracted files
anywhere and double-click `ColumGo.exe`: there is no installer, no DLL beside
it, no administrator prompt and no console window. It carries the pigeon icon
and a per-monitor DPI manifest. The marker makes the first run create
`ColumGoData/` beside the executable, so the whole folder can travel on a USB
stick.

## Raspberry Pi (arm64)

CI also publishes a Debian package as artefact `ColumGo-linux-arm64-deb`, named
`columgo_0.1.0+<sha8>_arm64.deb`. On Raspberry Pi OS 64 bits:

```bash
sudo apt install ./columgo_0.1.0+<sha8>_arm64.deb
```

It installs `/usr/bin/columgo`, `/usr/bin/columgo-cli`, a desktop entry and the
manual pages. The package is built on CI from the native arm64 executables;
nothing is compiled on the board. For a copy with no installation at all, use
`ColumGo-linux-arm64-zip` (`ColumGo-linux-arm64-<sha8>.zip`) instead: it holds
the two binaries, `columgo.portable` and the same [LEIA-ME.md](LEIA-ME.md). CI
extracts it onto a clean home, starts the CLI and checks that `ColumGoData/` is
created beside the executable. The plain `ColumGo-linux-arm64` artefact keeps
the two binaries for direct use.

## Licence

MIT. Third-party notices are listed in the repository history and in the
embedded font licence.
