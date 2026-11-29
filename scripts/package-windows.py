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


def import_problems(imports: str) -> list[str]:
    """Only toolchain runtime imports are rejected; system DLLs are normal."""
    bad = forbidden_dlls(dll_names(imports))
    return ["forbidden DLL imports: " + ", ".join(bad)] if bad else []


def _u16(data: bytes, offset: int) -> int:
    if offset + 2 > len(data):
        raise RuntimeError("truncated PE header")
    return int.from_bytes(data[offset : offset + 2], "little")


def pe_header_problems(data: bytes) -> list[str]:
    """Check the GUI subsystem and the resource section in the PE bytes."""
    try:
        if _u16(data, 0) != 0x5A4D:
            return ["ColumGo.exe is not a PE executable"]
        pe = _u16(data, 0x3C)
        if data[pe : pe + 4] != b"PE\0\0":
            return ["ColumGo.exe is not a PE executable"]
        count = _u16(data, pe + 6)
        optional_size = _u16(data, pe + 20)
        optional = pe + 24
        magic = _u16(data, optional)
        if magic not in (0x10B, 0x20B):
            return ["ColumGo.exe has an unknown optional header"]
        if _u16(data, optional + 68) != 2:
            return ["ColumGo.exe is not a Windows GUI executable"]
        names = []
        for index in range(count):
            start = optional + optional_size + index * 40
            names.append(data[start : start + 8].rstrip(b"\0").decode("ascii", "replace"))
        if ".rsrc" not in names:
            return ["ColumGo.exe has no embedded icon resources"]
    except RuntimeError as exc:
        return [str(exc)]
    return []


def inspect_exe(exe: pathlib.Path, objdump: str) -> tuple[list[str], list[str]]:
    """Read the PE headers and return imported DLLs plus any rejection."""
    imports = _objdump(objdump, "-p", exe)
    dlls = dll_names(imports)
    problems = import_problems(imports) + pe_header_problems(exe.read_bytes())
    return dlls, problems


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


def fake_pe(subsystem: int, resources: bool) -> bytes:
    """Minimal PE image for the header checks, without a compiler."""
    dos = bytearray(64)
    dos[0:2] = b"MZ"
    dos[0x3C:0x40] = (64).to_bytes(4, "little")
    coff = bytearray(
        b"PE\0\0"
        + (0x8664).to_bytes(2, "little")
        + (1).to_bytes(2, "little")
        + bytes(12)
        + (240).to_bytes(2, "little")
        + (0).to_bytes(2, "little")
    )
    optional = bytearray(240)
    optional[0:2] = (0x20B).to_bytes(2, "little")
    optional[68:70] = subsystem.to_bytes(2, "little")
    section = bytearray(40)
    section[0:6] = b".rsrc\0" if resources else b".text\0"
    return bytes(dos + coff + optional + section)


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

        good_imports = "DLL Name: KERNEL32.dll\n"
        if import_problems(good_imports):
            raise SystemExit("self-test failed: system DLL rejected")
        if pe_header_problems(fake_pe(subsystem=2, resources=True)):
            raise SystemExit("self-test failed: valid PE headers rejected")
        poor = pe_header_problems(fake_pe(subsystem=3, resources=True))
        if poor != ["ColumGo.exe is not a Windows GUI executable"]:
            raise SystemExit(f"self-test failed: console subsystem accepted: {poor}")
        broken = import_problems("DLL Name: libwinpthread-1.dll\n")
        broken += pe_header_problems(fake_pe(subsystem=2, resources=False))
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
