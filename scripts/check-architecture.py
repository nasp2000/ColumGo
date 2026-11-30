#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Architecture guards.

The project is layered: the domain knows nothing about storage, documents or
the window; the document engine knows nothing about the window; the headless
command line must stay free of the graphical toolkit.

Run with --self-test to check the guard itself.
"""
from __future__ import annotations

import pathlib
import re
import sys
import tempfile

MODULE = "github.com/nasp2000/columgo"

RULES = {
    "internal/core": [
        "database/sql",
        "fyne.io/",
        MODULE + "/internal/store",
        MODULE + "/internal/ui",
        MODULE + "/internal/service",
        MODULE + "/internal/doc",
        MODULE + "/internal/platform",
    ],
    "internal/doc": [
        "fyne.io/",
        MODULE + "/internal/store",
        MODULE + "/internal/ui",
        MODULE + "/internal/service",
        MODULE + "/internal/platform",
    ],
    "internal/store": ["fyne.io/", MODULE + "/internal/ui"],
    "internal/i18n": ["fyne.io/", MODULE + "/internal/ui"],
    "internal/platform": ["fyne.io/", MODULE + "/internal/ui"],
    "internal/mcp": ["fyne.io/", MODULE + "/internal/ui"],
    "cmd/columgo-cli": ["fyne.io/", MODULE + "/internal/ui"],
    "cmd/columgo-mcp": ["fyne.io/", MODULE + "/internal/ui"],
}

IMPORT_BLOCK = re.compile(r"import\s*(\((?:[^)]*)\)|\"[^\"]+\")", re.S)
QUOTED = re.compile(r'"([^"]+)"')


def imports_of(path: pathlib.Path) -> list[str]:
    text = path.read_text(encoding="utf-8", errors="replace")
    found: list[str] = []
    for match in IMPORT_BLOCK.finditer(text):
        found.extend(QUOTED.findall(match.group(1)))
    return found


def check(root: pathlib.Path) -> list[str]:
    problems: list[str] = []
    for gofile in sorted(root.rglob("*.go")):
        if "vendor" in gofile.parts:
            continue
        rel = gofile.relative_to(root)
        package = rel.parent.as_posix()
        rules = None
        for prefix, forbidden in RULES.items():
            if package == prefix or package.startswith(prefix + "/"):
                rules = forbidden
                break
        if not rules:
            continue
        for imp in imports_of(gofile):
            for bad in rules:
                if imp == bad or (bad.endswith("/") and imp.startswith(bad)):
                    problems.append(f"{rel}: imports {imp} (forbidden in {package})")
    return problems


def self_test() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = pathlib.Path(tmp)
        (root / "internal/core").mkdir(parents=True)
        (root / "internal/core/good.go").write_text(
            "package core\n\nimport \"fmt\"\n", encoding="utf-8"
        )
        (root / "internal/core/bad.go").write_text(
            "package core\n\nimport (\n\t\"database/sql\"\n)\n", encoding="utf-8"
        )
        (root / "internal/mcp").mkdir(parents=True)
        (root / "internal/mcp/server.go").write_text(
            "package mcp\n\nimport (\n\t\"fyne.io/fyne/v2/app\"\n)\n", encoding="utf-8"
        )
        (root / "cmd/columgo-cli").mkdir(parents=True)
        (root / "cmd/columgo-cli/main.go").write_text(
            "package main\n\nimport (\n\t\"fyne.io/fyne/v2/app\"\n)\n", encoding="utf-8"
        )
        (root / "cmd/columgo-mcp").mkdir(parents=True)
        (root / "cmd/columgo-mcp/main.go").write_text(
            "package main\n\nimport (\n\t\"fyne.io/fyne/v2/app\"\n)\n", encoding="utf-8"
        )
        problems = check(root)
        if len(problems) != 4:
            raise SystemExit(f"self-test failed: expected 4 problems, got {problems}")


def main() -> int:
    root = pathlib.Path(__file__).resolve().parent.parent
    if "--self-test" in sys.argv:
        self_test()
        print("architecture guard: self-test ok")
        return 0
    problems = check(root)
    for p in problems:
        print(p, file=sys.stderr)
    if problems:
        return 1
    print("architecture guard: ok")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
