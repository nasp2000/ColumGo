# Building and contributing

ColumGo is a desktop application for pigeon lofts, written in Go, with a
printable A4 document engine as its centrepiece.

## Before you start

- Open an issue for a new feature or a behaviour change; small fixes can go
  straight to a pull request.
- Never attach real breeder data, photographs or ring numbers. Reduce a failing
  case to a synthetic example.
- Keep `internal/core` free of operating-system calls, `database/sql` and
  `fyne`. Files, paths and windows belong to `internal/platform` and
  `internal/ui`.

## What a good change contains

1. **The behaviour**, in the layer it belongs to, with validation and a
   message that names the field or the value.
2. **Tests with three variations**: typical input, a boundary (empty, n = 1,
   extreme value, tie) and invalid input.
3. **A regression test** when a bug is fixed.
4. **The interface path** when the feature is reachable from a screen: the
   action, its validation and its persistence.
5. **Documentation**: the user guide section and, when a convention is
   involved, `docs/DECISIONS.md`.

## Build and test

```bash
gofmt -l .
go vet ./...
go test ./...
python3 scripts/check-architecture.py
python3 scripts/check-headers.py
python3 scripts/check-links.py
python3 scripts/check-neutral.py
```

The graphical build needs the OpenGL and X11 development packages:

```bash
sudo apt install libgl1-mesa-dev libegl1-mesa-dev xorg-dev libxkbcommon-dev \
  libwayland-dev wayland-protocols
```

## Style

- Code, comments and this documentation are in English; the interface ships a
  Portuguese catalogue (default) and an English one.
- No `panic` on paths that touch user data; return an error with context.
- No new dependency without a reason and a permissive licence. Versions stay
  fixed in `go.mod`/`go.sum`; CI downloads them and verifies their hashes.
  There is no `vendor` directory.
- No commercial product names, screenshots or captured files in the tree.

## Pull requests

- One topic per pull request.
- Describe the problem, the change and how you tested it, including the
  platform (Windows amd64 or Raspberry Pi 4 / 5 arm64).
- CI must be green before merge.

## Code of Conduct

Participation is covered by [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
