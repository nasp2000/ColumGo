#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""The published tree stays neutral.

No document, comment or message may describe the software by comparison with
another product. The generic vocabulary below is always checked; additional
terms can be listed, one per line, in `.neutral-terms.local`, which is local
and never published.
"""
from __future__ import annotations

import pathlib
import sys
import tempfile

WORDS = [
    "competitor",
    "competitors",
    "parity",
    "reference product",
    "clone of",
    "replica of",
]

TEXT_SUFFIXES = {".md", ".go", ".json", ".yml", ".yaml", ".sql", ".py", ".txt"}
LOCAL_TERMS = ".neutral-terms.local"


def terms(root: pathlib.Path) -> list[str]:
    found = list(WORDS)
    extra = root / LOCAL_TERMS
    if extra.exists():
        found += [
            line.strip().lower()
            for line in extra.read_text(encoding="utf-8").splitlines()
            if line.strip() and not line.startswith("#")
        ]
    return found


def check(root: pathlib.Path) -> list[str]:
    words = terms(root)
    problems: list[str] = []
    for path in sorted(root.rglob("*")):
        if not path.is_file() or path.suffix.lower() not in TEXT_SUFFIXES:
            continue
        if "vendor" in path.parts or ".git" in path.parts:
            continue
        if path.resolve() == pathlib.Path(__file__).resolve():
            continue
        text = path.read_text(encoding="utf-8", errors="replace").lower()
        for word in words:
            if word in text:
                problems.append(f"{path.relative_to(root)}: contains {word!r}")
    return problems


def self_test() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = pathlib.Path(tmp)
        (root / "neutral.md").write_text("# ColumGo\n", encoding="utf-8")
        (root / "bad.md").write_text("better than the competitor\n", encoding="utf-8")
        problems = check(root)
        if len(problems) != 1:
            raise SystemExit(f"self-test failed: {problems}")


def main() -> int:
    root = pathlib.Path(__file__).resolve().parent.parent
    if "--self-test" in sys.argv:
        self_test()
        print("neutral wording: self-test ok")
        return 0
    problems = check(root)
    for p in problems:
        print(p, file=sys.stderr)
    if problems:
        return 1
    print("neutral wording: ok")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
