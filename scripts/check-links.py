#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Markdown links in the repository must point at files that exist."""
from __future__ import annotations

import pathlib
import re
import sys
import tempfile

LINK = re.compile(r"\]\(([^)\s]+)\)")
SKIP_PREFIX = ("http://", "https://", "mailto:", "#")


def check(root: pathlib.Path) -> list[str]:
    problems: list[str] = []
    for doc in sorted(root.rglob("*.md")):
        if "vendor" in doc.parts:
            continue
        for target in LINK.findall(doc.read_text(encoding="utf-8", errors="replace")):
            if target.startswith(SKIP_PREFIX):
                continue
            path = target.split("#", 1)[0]
            if not path:
                continue
            resolved = (doc.parent / path).resolve()
            if not resolved.exists():
                problems.append(f"{doc.relative_to(root)}: broken link {target}")
    return problems


def self_test() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = pathlib.Path(tmp)
        (root / "exists.md").write_text("# x\n", encoding="utf-8")
        (root / "doc.md").write_text(
            "[ok](exists.md)\n[bad](missing.md)\n[web](https://example.org)\n",
            encoding="utf-8",
        )
        problems = check(root)
        if len(problems) != 1 or "missing.md" not in problems[0]:
            raise SystemExit(f"self-test failed: {problems}")


def main() -> int:
    root = pathlib.Path(__file__).resolve().parent.parent
    if "--self-test" in sys.argv:
        self_test()
        print("document links: self-test ok")
        return 0
    problems = check(root)
    for p in problems:
        print(p, file=sys.stderr)
    if problems:
        return 1
    print("document links: ok")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
