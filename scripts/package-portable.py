#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Build and verify the fixed-manifest portable archives.

The first run creates ``ColumGoData/`` beside the executables with no setup
step. Nothing else is copied from the build folder, so an old DLL,
installer or sample document can never leak into a package. The Windows image is checked for the
GUI subsystem, embedded resources and clean imports; the arm64 image is checked
for an corresponding ELF machine header and can be smoke-tested on a clean home.
"""
from __future__ import annotations

import argparse
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import zipfile

README = "PORTABLE.md"
README_SECTIONS = (
    "## Start without administrator rights",
    "## Data folder",
    "## Backup and restore",
    "## A4 printing",
)
# One readme travels in both archives, so it answers both platforms.
README_TERMS = ("ColumGoData", "database/", "exports/", "A4")
# Linux launcher templates travel in the source tree, not in dist/ (ignored).
TEMPLATES = pathlib.Path(__file__).resolve().parent / "portable"
FORBIDDEN_DLLS = ("libgcc", "libwinpthread", "libstdc++", "libssp")
AARCH64 = 183
X86_64 = 62

PLATFORMS = {
    "windows": {
        "manifest": ("ColumGo.exe", "columgo-cli.exe", README),
        "executables": ("ColumGo.exe", "columgo-cli.exe"),
        "archive": "ColumGo-windows-x64",
    },
    "linux-arm64": {
        "manifest": ("columgo", "columgo-cli", "ColumGo.sh", "ColumGo.desktop", README),
        "executables": ("columgo", "columgo-cli", "ColumGo.sh"),
        "archive": "ColumGo-linux-arm64",
    },
    "linux-x64": {
        "manifest": ("columgo", "columgo-cli", "ColumGo.sh", "ColumGo.desktop", README),
        "executables": ("columgo", "columgo-cli", "ColumGo.sh"),
        "archive": "ColumGo-linux-x64",
    },
}

ELF_MACHINES = {
    "linux-arm64": (AARCH64, "arm64"),
    "linux-x64": (X86_64, "x86-64"),
}


def spec_for(platform: str) -> dict:
    try:
        return PLATFORMS[platform]
    except KeyError as exc:
        raise RuntimeError(f"unknown platform: {platform!r}") from exc


def check_manifest(names: object, platform: str) -> list[str]:
    """Accept only the fixed file names that belong in this archive."""
    got = list(names)
    want = set(spec_for(platform)["manifest"])
    problems: list[str] = []
    if len(got) != len(set(got)):
        problems.append("duplicate archive entries")
    for name in sorted(want - set(got)):
        problems.append(f"missing {name}")
    for name in sorted(set(got) - want):
        problems.append(f"unexpected {name!r}")
    for name in sorted(set(got)):
        if "/" in name or "\\" in name or name.startswith("."):
            problems.append(f"unsafe path {name!r}")
    return problems


def check_readme(text: str) -> list[str]:
    """The readme must answer the four questions a portable user has."""
    problems = []
    for heading in README_SECTIONS:
        if heading not in text:
            problems.append(f"{README} is missing {heading!r}")
    for term in README_TERMS:
        if term not in text:
            problems.append(f"{README} is missing {term!r}")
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


def dll_names(imports: str) -> list[str]:
    return [
        line.split()[-1]
        for line in imports.splitlines()
        if line.strip().startswith("DLL Name:")
    ]


def import_problems(imports: str) -> list[str]:
    bad = forbidden_dlls(dll_names(imports))
    return ["forbidden DLL imports: " + ", ".join(bad)] if bad else []


def _objdump(objdump: str, exe: pathlib.Path) -> str:
    try:
        return subprocess.check_output(
            [objdump, "-p", str(exe)], text=True, errors="replace"
        )
    except (OSError, subprocess.CalledProcessError) as exc:
        raise RuntimeError(f"cannot inspect {exe}: {exc}") from exc


def _u16(data: bytes, offset: int) -> int:
    if offset + 2 > len(data):
        raise RuntimeError("truncated image header")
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
        if _u16(data, optional) not in (0x10B, 0x20B):
            return ["ColumGo.exe has an unknown optional header"]
        if _u16(data, optional + 68) != 2:
            return ["ColumGo.exe is not a Windows GUI executable"]
        names = []
        for index in range(count):
            start = optional + optional_size + index * 40
            names.append(
                data[start : start + 8].rstrip(b"\0").decode("ascii", "replace")
            )
        if ".rsrc" not in names:
            return ["ColumGo.exe has no embedded icon resources"]
    except RuntimeError as exc:
        return [str(exc)]
    return []


def elf_header_problems(data: bytes, machine: int = AARCH64, arch: str = "arm64") -> list[str]:
    """Check the 64-bit little-endian ELF header for the target architecture."""
    if len(data) < 20 or data[:4] != b"\x7fELF":
        return ["columgo is not an ELF executable"]
    if data[4] != 2 or data[5] != 1:
        return ["columgo is not a 64-bit little-endian executable"]
    if int.from_bytes(data[18:20], "little") != machine:
        return [f"columgo is not an {arch} executable"]
    if int.from_bytes(data[16:18], "little") not in (2, 3):
        return ["columgo is not an executable ELF image"]
    return []


def image_problems(exe: pathlib.Path, objdump: str, platform: str) -> list[str]:
    """Return header/import rejections for the graphical executable."""
    data = exe.read_bytes()
    if platform in ELF_MACHINES:
        machine, arch = ELF_MACHINES[platform]
        return elf_header_problems(data, machine, arch)
    return import_problems(_objdump(objdump, exe)) + pe_header_problems(data)


def archive_problems(archive: zipfile.ZipFile, platform: str) -> list[str]:
    """Shared manifest and readme checks for make, check and extract."""
    names = archive.namelist()
    problems = check_manifest(names, platform)
    if README in names:
        text = archive.read(README).decode("utf-8", errors="replace")
        problems += check_readme(text)
    return problems


def make(args: argparse.Namespace) -> None:
    spec = spec_for(args.platform)
    version = args.version.strip().lower()
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?", version):
        raise RuntimeError(f"invalid release version: {args.version!r}")
    expected = f"{spec['archive']}-{version}.zip"
    out = pathlib.Path(args.out)
    if out.name != expected:
        raise RuntimeError(f"archive name {out.name!r}, want {expected!r}")

    sources = {
        README: pathlib.Path(args.readme),
    }
    if args.platform == "windows":
        sources["ColumGo.exe"] = pathlib.Path(args.exe)
        sources["columgo-cli.exe"] = pathlib.Path(args.cli)
    else:
        sources["columgo"] = pathlib.Path(args.exe)
        sources["columgo-cli"] = pathlib.Path(args.cli)
        sources["ColumGo.sh"] = TEMPLATES / "ColumGo.sh"
        sources["ColumGo.desktop"] = TEMPLATES / "ColumGo.desktop"

    for name, path in sources.items():
        if not path.is_file():
            raise RuntimeError(f"{name} not found at {path}")
    problems = check_readme(sources[README].read_text(encoding="utf-8"))
    if problems:
        raise RuntimeError("; ".join(problems))

    out.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as archive:
        for name, path in sources.items():
            info = zipfile.ZipInfo(name)
            executable = name in ("columgo", "columgo-cli", "ColumGo.sh", "ColumGo.desktop", "ColumGo.exe", "columgo-cli.exe")
            info.external_attr = (0o755 if executable else 0o644) << 16
            archive.writestr(info, path.read_bytes())
    print(out)


def check(args: argparse.Namespace) -> int:
    problems: list[str] = []
    with zipfile.ZipFile(args.zip) as archive:
        problems += archive_problems(archive, args.platform)
    gui = spec_for(args.platform)["executables"][0]
    problems += image_problems(pathlib.Path(args.exe), args.objdump, args.platform)
    for problem in problems:
        print(problem, file=sys.stderr)
    if problems:
        return 1
    print(f"{args.platform} package: ok")
    return 0


def extract(args: argparse.Namespace) -> None:
    """Unpack a verified archive into a folder, keeping the CLI executable."""
    with zipfile.ZipFile(args.zip) as archive:
        problems = archive_problems(archive, args.platform)
        if problems:
            raise RuntimeError("; ".join(problems))
        target = pathlib.Path(args.dir)
        target.mkdir(parents=True, exist_ok=True)
        archive.extractall(target)
    for name in spec_for(args.platform)["executables"]:
        (target / name).chmod(0o755)
    print(target)


def check_readme_file(args: argparse.Namespace) -> int:
    problems = check_readme(pathlib.Path(args.file).read_text(encoding="utf-8"))
    for problem in problems:
        print(problem, file=sys.stderr)
    if problems:
        return 1
    print(f"{args.platform} readme: ok")
    return 0


def smoke(args: argparse.Namespace) -> int:
    """Start the extracted Linux CLI on a clean home and check its data."""
    if args.platform not in ELF_MACHINES:
        raise RuntimeError("runtime smoke needs a Linux host")
    root = pathlib.Path(args.dir).resolve()
    problems = check_manifest([path.name for path in root.iterdir()], args.platform)
    cli = root / "columgo-cli"
    if not cli.is_file() or not os.access(cli, os.X_OK):
        problems.append("columgo-cli is not executable")
    sh = root / "ColumGo.sh"
    if not sh.is_file() or not os.access(sh, os.X_OK):
        problems.append("ColumGo.sh is not executable")
    desktop = root / "ColumGo.desktop"
    if not desktop.is_file():
        problems.append("ColumGo.desktop is missing")
    if problems:
        for problem in problems:
            print(problem, file=sys.stderr)
        return 1

    with tempfile.TemporaryDirectory() as home:
        env = os.environ.copy()
        env["HOME"] = home
        xdg = pathlib.Path(home) / "xdg"
        env["XDG_DATA_HOME"] = str(xdg)
        env["XDG_CONFIG_HOME"] = str(xdg / "config")
        env["XDG_CACHE_HOME"] = str(xdg / "cache")
        for command in (["version"], ["pdf", "--demo", "--out", "unused.pdf"]):
            result = subprocess.run(
                [str(cli), *command],
                cwd=root,
                env=env,
                capture_output=True,
                text=True,
                timeout=120,
            )
            if result.returncode != 0:
                print(
                    f"clean start failed: {' '.join(command)}: {result.stderr.strip()}",
                    file=sys.stderr,
                )
                return 1
        data = root / "ColumGoData"
        pdf = data / "exports" / "pedigree-demo.pdf"
        if not data.is_dir():
            print(f"{data.name} was not created beside the executable", file=sys.stderr)
            return 1
        if not pdf.is_file() or pdf.stat().st_size < 1000:
            print("the first document was not written into ColumGoData/exports", file=sys.stderr)
            return 1
        if xdg.exists():
            print("the portable copy wrote into the user's config/data folders", file=sys.stderr)
            return 1
    print("portable smoke: ok")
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


def fake_elf(machine: int = AARCH64, elf_class: int = 2) -> bytes:
    """Minimal ELF image for the arm64 header checks, without a compiler."""
    header = bytearray(64)
    header[0:4] = b"\x7fELF"
    header[4] = elf_class
    header[5] = 1
    header[16:18] = (2).to_bytes(2, "little")
    header[18:20] = machine.to_bytes(2, "little")
    return bytes(header)


def self_test() -> None:
    """Typical, boundary and invalid cases of both package contracts."""
    global TEMPLATES
    saved_templates = TEMPLATES
    with tempfile.TemporaryDirectory() as tmp:
        root = pathlib.Path(tmp)
        missing = make
        readme_text = "\n".join(["# ColumGo portable package", *README_SECTIONS, *[f"Term: {t}." for t in README_TERMS]])
        for platform, spec in PLATFORMS.items():
            gui = spec["executables"][0]
            cli = spec["executables"][1]
            sources = {
                gui: root / platform / gui,
                cli: root / platform / cli,
                README: root / platform / README,
            }
            if platform != "windows":
                sources["ColumGo.sh"] = root / platform / "ColumGo.sh"
                sources["ColumGo.desktop"] = root / platform / "ColumGo.desktop"
            for name, path in sources.items():
                path.parent.mkdir(parents=True, exist_ok=True)
                machine = ELF_MACHINES[platform][0] if platform in ELF_MACHINES else AARCH64
                image = (
                    fake_pe(2, True) if platform == "windows" and name == gui
                    else fake_elf(machine=machine) if name == gui
                    else b"binary"
                )
                path.write_bytes(image if name != README else readme_text.encode("utf-8"))

            out = root / platform / "dist" / f"{spec['archive']}-v1.0.0.zip"
            make(
                argparse.Namespace(
                    platform=platform,
                    version="v1.0.0",
                    out=str(out),
                    exe=str(sources[gui]),
                    cli=str(sources[cli]),
                    readme=str(sources[README]),
                )
            )
            with zipfile.ZipFile(out) as archive:
                names = archive.namelist()
                issues = archive_problems(archive, platform)
            if issues or set(names) != set(spec["manifest"]):
                raise SystemExit(f"self-test failed: {platform} manifest {names}: {issues}")

            unpacked = root / platform / "unpacked"
            extract(argparse.Namespace(platform=platform, zip=str(out), dir=str(unpacked)))
            for name in spec["manifest"]:
                if not (unpacked / name).is_file():
                    raise SystemExit(f"self-test failed: {platform} extraction lost {name}")
            for name in spec["executables"]:
                if not os.access(unpacked / name, os.X_OK):
                    raise SystemExit(f"self-test failed: {platform} {name} lost execute bit")
            with zipfile.ZipFile(out) as archive:
                modes = {i.filename: (i.external_attr >> 16) & 0o777 for i in archive.infolist()}
                if platform != "windows":
                    for launcher in ("ColumGo.sh", "ColumGo.desktop"):
                        if modes.get(launcher) != 0o755:
                            raise SystemExit(f"self-test failed: {platform} {launcher} mode {modes.get(launcher):o}")
                    desktop_text = archive.read("ColumGo.desktop").decode("utf-8")
                    if "Exec=" not in desktop_text or "ColumGo.sh" not in desktop_text:
                        raise SystemExit(f"self-test failed: {platform} launcher entry invalid")
                if modes.get(gui) != 0o755:
                    raise SystemExit(f"self-test failed: {platform} {gui} mode {modes.get(gui):o}")

            bad_names = [gui, cli, "dist/pedigree.pdf", f"../{README}"]
            if not any("missing" in p for p in check_manifest(bad_names, platform)):
                raise SystemExit(f"self-test failed: {platform} missing files not reported")
            if not any("unexpected" in p for p in check_manifest(bad_names, platform)):
                raise SystemExit(f"self-test failed: {platform} extra file not reported")
            if not any("unsafe path" in p for p in check_manifest(bad_names, platform)):
                raise SystemExit(f"self-test failed: {platform} path not reported")
            if check_manifest(names + [gui], platform) == []:
                raise SystemExit(f"self-test failed: {platform} duplicate accepted")
            if not check_readme(f"# {README}\n"):
                raise SystemExit(f"self-test failed: {platform} short readme accepted")
            extra = root / platform / "old-marker.zip"
            with zipfile.ZipFile(extra, "w") as archive:
                for name, path in sources.items():
                    archive.write(path, arcname=name)
                archive.writestr("columgo.portable", b"")
            with zipfile.ZipFile(extra) as archive:
                if not any("unexpected" in p for p in archive_problems(archive, platform)):
                    raise SystemExit(f"self-test failed: {platform} stale marker accepted")

        if forbidden_dlls(["KERNEL32.dll", "USER32.dll"]):
            raise SystemExit("self-test failed: system DLL rejected")
        bad_dlls = forbidden_dlls(["libgcc_s_dw2-1.dll", "libstdc++-6.dll", "kernel32.dll"])
        if bad_dlls != ["libgcc_s_dw2-1.dll", "libstdc++-6.dll"]:
            raise SystemExit(f"self-test failed: runtime imports {bad_dlls}")
        if import_problems("DLL Name: KERNEL32.dll\n"):
            raise SystemExit("self-test failed: system DLL rejected")
        if pe_header_problems(fake_pe(subsystem=2, resources=True)):
            raise SystemExit("self-test failed: valid PE headers rejected")
        console = pe_header_problems(fake_pe(subsystem=3, resources=True))
        if console != ["ColumGo.exe is not a Windows GUI executable"]:
            raise SystemExit(f"self-test failed: console subsystem accepted: {console}")
        broken = import_problems("DLL Name: libwinpthread-1.dll\n")
        broken += pe_header_problems(fake_pe(subsystem=2, resources=False))
        if len(broken) != 2 or not any("forbidden DLL" in p for p in broken):
            raise SystemExit(f"self-test failed: broken PE accepted: {broken}")
        if elf_header_problems(fake_elf()):
            raise SystemExit("self-test failed: valid arm64 header rejected")
        if elf_header_problems(fake_elf(machine=X86_64), X86_64, "x86-64"):
            raise SystemExit("self-test failed: valid x86-64 header rejected")
        for bad in (fake_elf(machine=62), fake_elf(elf_class=1), b"not elf"):
            if not elf_header_problems(bad):
                raise SystemExit(f"self-test failed: bad arm64 header accepted: {bad[:8]!r}")
        if not elf_header_problems(fake_elf(machine=AARCH64), X86_64, "x86-64"):
            raise SystemExit("self-test failed: arm64 header accepted as x86-64")
        try:
            smoke(argparse.Namespace(platform="windows", dir=str(root)))
        except RuntimeError:
            pass
        else:
            raise SystemExit("self-test failed: Windows smoke accepted")

        # Missing launcher templates must stop the package before writing a zip.
        TEMPLATES = root / "no-templates"
        missing_readme = root / "missing-case.md"
        missing_readme.write_text(readme_text, encoding="utf-8")
        missing_exe = root / "columgo"
        missing_cli = root / "columgo-cli"
        missing_exe.write_bytes(b"x")
        missing_cli.write_bytes(b"x")
        try:
            missing(
                argparse.Namespace(
                    platform="linux-x64", version="v1.0.0",
                    out=str(root / "x" / "ColumGo-linux-x64-v1.0.0.zip"),
                    exe=str(missing_exe), cli=str(missing_cli), readme=str(missing_readme),
                )
            )
        except RuntimeError as exc:
            if "ColumGo.sh not found" not in str(exc):
                raise SystemExit(f"self-test failed: unexpected error {exc}") from exc
        else:
            raise SystemExit("self-test failed: missing launcher template accepted")
        TEMPLATES = saved_templates


def parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--platform", choices=sorted(PLATFORMS), required=True)
    commands = p.add_subparsers(dest="command", required=True)

    pack = commands.add_parser("make", help="write the fixed-manifest zip")
    pack.add_argument("--exe", required=True)
    pack.add_argument("--cli", required=True)
    pack.add_argument("--readme", required=True)
    pack.add_argument("--version", required=True)
    pack.add_argument("--out", required=True)

    verify = commands.add_parser("check", help="verify manifest, readme and image")
    verify.add_argument("--zip", required=True)
    verify.add_argument("--exe", required=True)
    verify.add_argument("--objdump", default="objdump")

    unpack = commands.add_parser("extract", help="unpack a verified archive")
    unpack.add_argument("--zip", required=True)
    unpack.add_argument("--dir", required=True)

    readme = commands.add_parser("check-readme", help="verify the published readme")
    readme.add_argument("--file", required=True)

    smoke_cmd = commands.add_parser("smoke", help="start the extracted Linux CLI on a clean home")
    smoke_cmd.add_argument("--dir", required=True)
    return p


def main(argv: list[str] | None = None) -> int:
    argv = sys.argv[1:] if argv is None else argv
    if argv == ["--self-test"]:
        self_test()
        print("portable package: self-test ok")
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
    if args.command == "smoke":
        return smoke(args)
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
