#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Build and verify the portable Windows archive.

The archive has a fixed manifest: the graphical executable, the headless
command line and the Portuguese readme. Nothing else is copied from the build
folder, so an old DLL, installer or sample document can never leak into a
release. The optional object dump check keeps the graphical executable a
single self-contained Windows GUI program with embedded resources.
"""
from __future__ import annotations

import argparse
import pathlib
import re
import subprocess
import sys
import tempfile
import zipfile

MANIFEST = ("ColumGo.exe", "columgo-cli.exe", "LEIA-ME.md")
EXECUTABLES = ("ColumGo.exe", "columgo-cli.exe")
FORBIDDEN_DLLS = ("libgcc", "libwinpthread", "libstdc++", "libssp")
README_SECTIONS = (
    "## Arranque sem administrador",
    "## Diretório de dados",
    "## Modo portátil",
    "## Backup e restauro",
    "## Impressão A4",
)
README_TERMS = ("columgo.portable", "%LOCALAPPDATA%", "ColumGoData", "A4")


def check_manifest(names: object) -> list[str]:
    """Accept only the three plain file names that belong in the archive."""
    got = set(names)
    problems = []
    for want in MANIFEST:
        if want not in got:
            problems.append(f"missing {want}")
    for name in sorted(got - set(MANIFEST)):
        problems.append(f"unexpected {name!r}")
    for name in sorted(got):
        if "/" in name or "\\" in name or name.startswith("."):
            problems.append(f"unsafe path {name!r}")
    return problems


def check_readme(text: str) -> list[str]:
    """The readme must answer the five questions a portable user has."""
    problems = []
    for heading in README_SECTIONS:
        if heading not in text:
            problems.append(f"LEIA-ME.md is missing {heading!r}")
    for term in README_TERMS:
        if term not in text:
            problems.append(f"LEIA-ME.md is missing {term!r}")
    return problems


def forbidden_dlls(names: object) -> list[str]:
    """Return toolchain runtime imports; system libraries are allowed."""
    return sorted(
        {
            name
            for name in names
            if any(bad in name.lower() for bad in FORBIDDEN_DLLS)
        }
    )


def _objdump(objdump: str, flag: str, exe: pathlib.Path) -> str:
    try:
        return subprocess.check_output(
            [objdump, flag, str(exe)], text=True, errors="replace"
        )
    except (OSError, subprocess.CalledProcessError) as exc:
        raise RuntimeError(f"cannot inspect {exe}: {exc}") from exc


def dll_names(imports: str) -> list[str]:
    return [
        line.split()[-1]
        for line in imports.splitlines()
        if line.strip().startswith("DLL Name:")
    ]


def pe_problems(imports: str, sections: str) -> list[str]:
    """Pure PE checks, kept separate from the object dump invocation."""
    problems = []
    bad = forbidden_dlls(dll_names(imports))
    if bad:
        problems.append("forbidden DLL imports: " + ", ".join(bad))
    if ".rsrc" not in sections:
        problems.append("ColumGo.exe has no embedded icon resources")
    if not re.search(r"subsystem\s*:\s*windows[ _-]?gui", imports, re.IGNORECASE):
        problems.append("ColumGo.exe is not a Windows GUI executable")
    return problems


def inspect_exe(exe: pathlib.Path, objdump: str) -> tuple[list[str], list[str]]:
    """Read the PE headers and return imported DLLs plus any rejection."""
    imports = _objdump(objdump, "-p", exe)
    sections = _objdump(objdump, "-h", exe)
    return dll_names(imports), pe_problems(imports, sections)


def make(args: argparse.Namespace) -> None:
    sha = args.sha.strip().lower()
    if not re.fullmatch(r"[0-9a-f]{8,}", sha):
        raise RuntimeError(f"invalid commit sha: {args.sha!r}")
    expected = f"ColumGo-windows-amd64-{sha[:8]}.zip"
    out = pathlib.Path(args.out)
    if out.name != expected:
        raise RuntimeError(f"archive name {out.name!r}, want {expected!r}")

    sources = {
        EXECUTABLES[0]: pathlib.Path(args.exe),
        EXECUTABLES[1]: pathlib.Path(args.cli),
        "LEIA-ME.md": pathlib.Path(args.readme),
    }
    for name, path in sources.items():
        if not path.is_file():
            raise RuntimeError(f"{name} not found at {path}")
    readme_text = sources["LEIA-ME.md"].read_text(encoding="utf-8")
    problems = check_readme(readme_text)
    if problems:
        raise RuntimeError("; ".join(problems))

    out.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as archive:
        for name, path in sources.items():
            archive.write(path, arcname=name)
    print(out)


def check(args: argparse.Namespace) -> int:
    problems: list[str] = []
    with zipfile.ZipFile(args.zip) as archive:
        problems += check_manifest(archive.namelist())
        if "LEIA-ME.md" in archive.namelist():
            readme = archive.read("LEIA-ME.md").decode("utf-8", errors="replace")
            problems += check_readme(readme)
    dlls, pe_problems = inspect_exe(pathlib.Path(args.exe), args.objdump)
    problems += pe_problems
    print("imported DLLs: " + (", ".join(dlls) if dlls else "none"))
    for problem in problems:
        print(problem, file=sys.stderr)
    if problems:
        return 1
    print("windows package: ok")
    return 0


def extract(args: argparse.Namespace) -> None:
    """Unpack a verified archive into a temporary folder for installation."""
    with zipfile.ZipFile(args.zip) as archive:
        problems = check_manifest(archive.namelist())
        if problems:
            raise RuntimeError("; ".join(problems))
        target = pathlib.Path(args.dir)
        target.mkdir(parents=True, exist_ok=True)
        archive.extractall(target)
        print(target)


def check_readme_file(args: argparse.Namespace) -> int:
    text = pathlib.Path(args.file).read_text(encoding="utf-8")
    problems = check_readme(text)
    for problem in problems:
        print(problem, file=sys.stderr)
    if problems:
        return 1
    print("windows readme: ok")
    return 0


def self_test() -> None:
    """Typical, boundary and invalid cases of the package contract."""
    with tempfile.TemporaryDirectory() as tmp:
        root = pathlib.Path(tmp)
        readme_text = "\n".join(
            [
                "# LEIA-ME",
                *README_SECTIONS,
                "Use `columgo.portable`, `%LOCALAPPDATA%` e `ColumGoData`. Imprima em A4.",
            ]
        )
        sources = {
            "ColumGo.exe": root / "ColumGo.exe",
            "columgo-cli.exe": root / "columgo-cli.exe",
            "LEIA-ME.md": root / "LEIA-ME.md",
        }
        for name, path in sources.items():
            path.write_bytes(b"lua" if name.endswith(".exe") else readme_text.encode())
        out = root / "dist" / "ColumGo-windows-amd64-1234abcd.zip"
        make(
            argparse.Namespace(
                sha="1234abcdef012345",
                out=str(out),
                exe=str(sources["ColumGo.exe"]),
                cli=str(sources["columgo-cli.exe"]),
                readme=str(sources["LEIA-ME.md"]),
            )
        )
        with zipfile.ZipFile(out) as archive:
            names = archive.namelist()
        if check_manifest(names) or set(names) != set(MANIFEST):
            raise SystemExit(f"self-test failed: manifest {names}")
        if check_readme(readme_text):
            raise SystemExit("self-test failed: complete readme rejected")
        if forbidden_dlls(["KERNEL32.dll", "USER32.dll"]):
            raise SystemExit("self-test failed: system DLL rejected")

        unpacked = root / "unpacked"
        extract(argparse.Namespace(zip=str(out), dir=str(unpacked)))
        if not all((unpacked / name).is_file() for name in MANIFEST):
            raise SystemExit("self-test failed: extraction lost files")

        bad_names = [
            "ColumGo.exe",
            "columgo-cli.exe",
            "dist/pedigree.pdf",
            "../LEIA-ME.md",
        ]
        bad = check_manifest(bad_names)
        if not any("missing LEIA-ME.md" in p for p in bad):
            raise SystemExit(f"self-test failed: missing readme not reported: {bad}")
        if not any("unexpected" in p for p in bad):
            raise SystemExit(f"self-test failed: extra file not reported: {bad}")
        if not any("unsafe path" in p for p in bad):
            raise SystemExit(f"self-test failed: path not reported: {bad}")
        if not check_readme("# LEIA-ME\n"):
            raise SystemExit("self-test failed: short readme accepted")

        bad_dlls = forbidden_dlls(
            ["libgcc_s_dw2-1.dll", "libstdc++-6.dll", "kernel32.dll"]
        )
        if bad_dlls != ["libgcc_s_dw2-1.dll", "libstdc++-6.dll"]:
            raise SystemExit(f"self-test failed: runtime imports {bad_dlls}")

        good_imports = "Subsystem: Windows GUI\nDLL Name: KERNEL32.dll\n"
        good_sections = " 14 .rsrc RESC 00000000\n"
        if pe_problems(good_imports, good_sections):
            raise SystemExit("self-test failed: valid PE headers rejected")
        poor = pe_problems("Subsystem: Windows CUI\n", good_sections)
        if not any("not a Windows GUI" in p for p in poor):
            raise SystemExit(f"self-test failed: console subsystem accepted: {poor}")
        broken = pe_problems(
            "Subsystem: Windows GUI\nDLL Name: libwinpthread-1.dll\n", "text only"
        )
        if len(broken) != 2 or not any("forbidden DLL" in p for p in broken):
            raise SystemExit(f"self-test failed: broken PE accepted: {broken}")


def parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(description=__doc__)
    commands = p.add_subparsers(dest="command", required=True)

    pack = commands.add_parser("make", help="write the fixed-manifest zip")
    pack.add_argument("--exe", required=True)
    pack.add_argument("--cli", required=True)
    pack.add_argument("--readme", required=True)
    pack.add_argument("--sha", required=True)
    pack.add_argument("--out", required=True)

    verify = commands.add_parser("check", help="verify manifest, readme and PE headers")
    verify.add_argument("--zip", required=True)
    verify.add_argument("--exe", required=True)
    verify.add_argument("--objdump", default="objdump")

    unpack = commands.add_parser("extract", help="unpack a verified archive")
    unpack.add_argument("--zip", required=True)
    unpack.add_argument("--dir", required=True)

    readme = commands.add_parser("check-readme", help="verify the published readme")
    readme.add_argument("--file", required=True)
    return p


def main(argv: list[str] | None = None) -> int:
    argv = sys.argv[1:] if argv is None else argv
    if argv == ["--self-test"]:
        self_test()
        print("windows package: self-test ok")
        return 0
    args = parser().parse_args(argv)
    if args.command == "make":
        make(args)
        return 0
    if args.command == "check":
        return check(args)
    if args.command == "extract":
        extract(args)
        return 0
    if args.command == "check-readme":
        return check_readme_file(args)
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
