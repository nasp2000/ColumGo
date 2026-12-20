#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Measure the headless binary and guard the documented leanness budget.

The script never changes the source tree except when ``measure`` is asked to
write a record. ``verify`` measures a freshly built binary in CI with headroom;
``check`` validates a committed record without running any process.
"""
from __future__ import annotations

import argparse
import json
import os
import platform as host_platform
import resource
import shutil
import statistics
import subprocess
import sys
import tempfile
import time
from pathlib import Path

SCHEMA = 1
BUDGETS = {
    "startup_ms": 2000,
    "peak_rss_bytes": 300 << 20,
    "binary_bytes_linux_arm64": 80 << 20,
    "binary_bytes_windows_amd64": 90 << 20,
}
HEADROOM = 0.9
RUNS = 7
WORKLOADS = {
    "startup": ["version"],
    "pdf-demo": ["pdf", "--demo"],
}


def child_peak_rss() -> int:
    """Peak resident set of the children of this process, in bytes."""
    if not sys.platform.startswith("linux"):
        raise RuntimeError("RSS measurement is only supported on Linux")
    # Linux reports KiB. The value is a high-water mark, not a sum.
    return resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss * 1024


def run_once(binary: Path, args: list[str], env: dict[str, str]) -> float:
    started = time.perf_counter()
    result = subprocess.run(
        [str(binary), *args], env=env,
        stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, check=False,
    )
    if result.returncode != 0:
        raise RuntimeError(f"{binary} {args} exited {result.returncode}")
    return (time.perf_counter() - started) * 1000


def measure_target(binary: Path, args: list[str], runs: int) -> dict:
    with tempfile.TemporaryDirectory(prefix="columgo-footprint-") as tmp:
        local = Path(tmp) / binary.name
        shutil.copy2(binary, local)
        env = dict(os.environ)
        env["HOME"] = tmp
        env["XDG_DATA_HOME"] = os.path.join(tmp, "data")
        run_once(local, args, env)  # warm-up, excluded from samples
        samples = []
        peak = 0
        for _ in range(runs):
            samples.append(round(run_once(local, args, env), 3))
            peak = max(peak, child_peak_rss())
    return {
        "command": " ".join([binary.name, *args]),
        "runs": runs,
        "samples_ms": samples,
        "median_ms": round(statistics.median(samples), 3),
        "peak_rss_bytes": peak,
    }


def measure(binary: Path, out: Path, commit: str, runs: int) -> int:
    if not binary.is_file():
        print(f"footprint: binary not found: {binary}", file=sys.stderr)
        return 2
    record = {
        "schema": SCHEMA,
        "commit": commit,
        "host": {
            "os": host_platform.system(),
            "arch": host_platform.machine(),
            "go": os.environ.get("GO_VERSION", ""),
        },
        "budgets": dict(BUDGETS),
        "binary_bytes": binary.stat().st_size,
        "targets": {
            name: measure_target(binary, args, runs)
            for name, args in WORKLOADS.items()
        },
    }
    problems = check_record(record)
    if problems:
        for problem in problems:
            print(f"footprint: {problem}", file=sys.stderr)
        return 1
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(record, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    print(f"footprint: record written to {out}")
    return 0


def check_record(record: dict) -> list[str]:
    problems = []
    if record.get("schema") != SCHEMA:
        problems.append(f"unknown schema: {record.get('schema')!r}")
        return problems
    budgets = record.get("budgets")
    if not isinstance(budgets, dict):
        return problems + ["missing budgets"]
    for key, limit in BUDGETS.items():
        if budgets.get(key) != limit:
            problems.append(f"budget {key} = {budgets.get(key)!r}, want {limit}")
    targets = record.get("targets")
    if not isinstance(targets, dict) or set(targets) != set(WORKLOADS):
        return problems + [f"targets = {list(targets) if isinstance(targets, dict) else None}"]
    for name, target in targets.items():
        if not isinstance(target, dict):
            problems.append(f"target {name} is not an object")
            continue
        samples = target.get("samples_ms")
        if not isinstance(samples, list) or len(samples) < 3:
            problems.append(f"target {name} has fewer than 3 samples")
        if not isinstance(target.get("median_ms"), (int, float)):
            problems.append(f"target {name} has no median")
        if not isinstance(target.get("peak_rss_bytes"), int):
            problems.append(f"target {name} has no RSS")
        if isinstance(target.get("median_ms"), (int, float)) and target["median_ms"] > budgets["startup_ms"]:
            problems.append(f"target {name} startup {target['median_ms']} ms exceeds budget")
        if isinstance(target.get("peak_rss_bytes"), int) and target["peak_rss_bytes"] > budgets["peak_rss_bytes"]:
            problems.append(f"target {name} RSS {target['peak_rss_bytes']} exceeds budget")
    host = record.get("host", {})
    arch = host.get("arch", "")
    size_key = "binary_bytes_windows_amd64" if host.get("os") == "Windows" or str(arch).lower() == "amd64" else "binary_bytes_linux_arm64"
    size = record.get("binary_bytes")
    if not isinstance(size, int) or size > budgets[size_key]:
        problems.append(f"binary size {size!r} exceeds {size_key}")
    return problems


def check(path: Path) -> int:
    try:
        record = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as exc:
        print(f"footprint: unreadable record: {exc}", file=sys.stderr)
        return 1
    problems = check_record(record)
    for problem in problems:
        print(f"footprint: {problem}", file=sys.stderr)
    if problems:
        return 1
    print("footprint guard: ok")
    return 0


def verify(binary: Path, runs: int) -> int:
    if not binary.is_file():
        print(f"footprint: binary not found: {binary}", file=sys.stderr)
        return 2
    failed = False
    for name, args in WORKLOADS.items():
        target = measure_target(binary, args, runs)
        limit_ms = BUDGETS["startup_ms"] * HEADROOM
        limit_rss = BUDGETS["peak_rss_bytes"] * HEADROOM
        print(f"footprint: {name} median {target['median_ms']} ms / {limit_ms:.0f} ms, "
              f"peak RSS {target['peak_rss_bytes']} / {limit_rss:.0f} bytes")
        if target["median_ms"] > limit_ms or target["peak_rss_bytes"] > limit_rss:
            failed = True
    return 1 if failed else 0


def self_test() -> int:
    with tempfile.TemporaryDirectory(prefix="columgo-footprint-test-") as tmp:
        root = Path(tmp)
        binary = root / "fake-cli"
        binary.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
        binary.chmod(0o755)
        record_path = root / "record.json"
        if measure(binary, record_path, "test", 3) != 0:
            return 1
        if check(record_path) != 0:
            return 1
        record = json.loads(record_path.read_text(encoding="utf-8"))
        record["targets"]["startup"]["median_ms"] = BUDGETS["startup_ms"] + 1
        record_path.write_text(json.dumps(record), encoding="utf-8")
        if check(record_path) == 0:
            print("self-test: over-budget record was accepted", file=sys.stderr)
            return 1
        record["targets"]["startup"]["median_ms"] = 1
        record["schema"] = 99
        record_path.write_text(json.dumps(record), encoding="utf-8")
        if check(record_path) == 0:
            print("self-test: unknown schema was accepted", file=sys.stderr)
            return 1
        record_path.write_text("{not json", encoding="utf-8")
        if check(record_path) == 0:
            print("self-test: malformed record was accepted", file=sys.stderr)
            return 1
    print("self-test ok")
    return 0


def main(argv: list[str]) -> int:
    if argv == ["--self-test"]:
        return self_test()
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)
    m = sub.add_parser("measure", help="measure a binary and write a record")
    m.add_argument("--binary", required=True, type=Path)
    m.add_argument("--out", required=True, type=Path)
    m.add_argument("--commit", default="")
    m.add_argument("--runs", type=int, default=RUNS)
    c = sub.add_parser("check", help="validate a committed record")
    c.add_argument("--record", required=True, type=Path)
    v = sub.add_parser("verify", help="measure a fresh binary against the budget")
    v.add_argument("--binary", required=True, type=Path)
    v.add_argument("--runs", type=int, default=RUNS)
    args = parser.parse_args(argv)
    if args.command == "measure":
        if args.runs < 3:
            parser.error("--runs must be at least 3")
        return measure(args.binary, args.out, args.commit, args.runs)
    if args.command == "check":
        return check(args.record)
    if args.runs < 3:
        parser.error("--runs must be at least 3")
    return verify(args.binary, args.runs)


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
