#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Every Go file starts with the project licence identifier."""
from __future__ import annotations

import pathlib
import sys
import tempfile

HEADER = "// SPDX-License-Identifier: MIT"


def check(root: pathlib.Path) -> list[str]:
    problems: list[str] = []
    for gofile in sorted(root.rglob("*.go")):
        if "vendor" in gofile.parts:
            continue
        lines = gofile.read_text(encoding="utf-8", errors="replace").splitlines()
        if not lines or lines[0].strip() != HEADER:
            problems.append(f"{gofile.relative_to(root)}: missing '{HEADER}'")
    return problems


def self_test() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = pathlib.Path(tmp)
        (root / "good.go").write_text(HEADER + "\n\npackage x\n", encoding="utf-8")
        (root / "bad.go").write_text("package x\n", encoding="utf-8")
        problems = check(root)
        if len(problems) != 1 or "bad.go" not in problems[0]:
            raise SystemExit(f"self-test failed: {problems}")


def main() -> int:
    root = pathlib.Path(__file__).resolve().parent.parent
    if "--self-test" in sys.argv:
        self_test()
        print("licence headers: self-test ok")
        return 0
    problems = check(root)
    for p in problems:
        print(p, file=sys.stderr)
    if problems:
        return 1
    print("licence headers: ok")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
