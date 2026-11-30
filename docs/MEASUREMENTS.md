# Footprint measurements

The leanness budget is documented in the local planning file: startup under
2 s, normal memory under 300 MB, executable under 80 MB on Linux arm64 and
90 MB on Windows amd64. The machine-readable record is
[`measurements.json`](measurements.json).

## Method

`scripts/measure-footprint.py measure` runs the headless executable with its
own temporary data directory, once as a warm-up and then seven times. Each
run records wall-clock milliseconds; peak resident memory is read from the
child process high-water mark after every run. The median time and the highest
RSS are stored with the binary size and the commit that produced it.

`check` validates the committed record without starting any process, and
`verify` measures a freshly built binary in CI with 10 % headroom so a
regression fails the run before the budget is reached. The Go test
`cmd/columgo-cli/footprint_test.go` reads the record on every `go test ./...`;
it fails if a target, the binary size or the documented limits are missing or
out of range.

## Recorded result

| Target | Command | Median | Peak RSS | Budget |
|---|---|---:|---:|---:|
| linux/arm64 startup | `columgo-cli version` | 6.656 ms | 13.9 MiB | 2 s / 300 MB |
| linux/arm64 PDF | `columgo-cli pdf --demo` | 39.742 ms | 16.4 MiB | 2 s / 300 MB |
| linux/arm64 binary | `columgo-cli` | 10.6 MiB | — | 80 MB |

The window itself is not measured here: these are repeatable headless
workloads on the target architecture, without a display server or a noisy
desktop. The budget covers the CLI process family, not the graphical toolkit's
OpenGL memory; a windowed measurement remains a separate task.
