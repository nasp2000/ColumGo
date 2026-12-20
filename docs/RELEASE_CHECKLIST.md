# Release checklist

A public release is only published after every gate below passes on the exact
commit being tagged. Nothing is tagged until the owner explicitly requests it.

## Code and security gates

- [ ] `gofmt -l .` is empty, `go vet ./...` passes and `go test ./... -count=1`
      passes locally.
- [ ] CI run for the target commit is fully green: `Independent tests`
      (including `go test -race`, guards and vulnerability scan), `Clean
      machine restore and migration`, `Windows headless runtime`, `Windows
      amd64 portable` and `Raspberry Pi arm64 portable`.
- [ ] `go.mod`/`go.sum` had no unreviewed dependency changes and
      `govulncheck ./...` reports no known vulnerabilities.
- [ ] All changes are committed, pushed and the working tree is clean.
- [ ] Data and preferences stay in `ColumGoData/` beside the executable and no
      file is written to `%LOCALAPPDATA%`, `%APPDATA%` or XDG user folders.

## Functional acceptance

- [ ] Windows 10/11 clean VM: extract the zip, launch `ColumGo.exe`, create a
      pigeon, import a photo, edit contacts, run a backup and restore, import
      and export CSV, open the family tree, preview/print a pedigree and a
      flyer, check accents and A4 size, confirm `ColumGoData/` was created
      beside the executable and no AppData files were written.
- [ ] Raspberry Pi 4/5 64-bit clean system: extract the arm64 zip, run
      `./columgo`, repeat the same functional checks, and confirm printing on
      the local printer.
- [ ] CLI smoke on both platforms: `columgo-cli version`, `doctor`, `pdf
      --demo`, pigeon add/list, backup/restore.
- [ ] Read-only executable folder shows a clear fatal error and does not write
      to the user's app-data folders.
- [ ] Unknown or corrupt backup archives, oversized photos and traversal paths
      are rejected with translated messages.

## Versioning and publishing

- [ ] Set the release version in `cmd/columgo/main.go`, `cmd/columgo-cli` and
      `cmd/columgo-mcp` (`0.1.0` for the first public release) and move the
      `CHANGELOG.md` entries from `[Unreleased]` to the release heading with
      the date.
- [ ] Commit the version and changelog update and push; wait for the CI run on
      that commit to finish green.
- [ ] Create the signed/annotated tag `vX.Y.Z` and push it only when the owner
      asks.
- [ ] Download the exact Windows and Raspberry Pi zip artefacts from the green
      CI run, generate `SHA256SUMS`, and attach the two zips, their checksums
      and release notes to the GitHub Release.
- [ ] Verify the release page lists only the two portable zips, their checksums
      and the changelog summary; verify `PORTABLE.md` is inside both zips.
