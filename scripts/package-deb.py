#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Build and verify the native arm64 Debian package.

The package is built from the two linux/arm64 executables produced by CI. A
fixed manifest keeps build debris, sample documents and old binaries out of
the payload. The script writes a standard ar archive with a control tar and a
data tar, both xz compressed, so the result can be inspected and installed by
dpkg-deb without any packaging plugin. Verification covers the declared
version and architecture, the exact payload and modes, the ELF architecture of
both executables, the control metadata and the MD5 checksums.
"""
from __future__ import annotations

import argparse
import gzip
import hashlib
import io
import lzma
import pathlib
import re
import struct
import sys
import tarfile
import tempfile
from datetime import datetime, timezone

PACKAGE = "columgo"
ARCHITECTURE = "arm64"
VERSION_PREFIX = "0.1.0+"
MAINTAINER = "Nuno <nuno@nasp.pt>"
HOMEPAGE = "https://github.com/nasp2000/ColumGo"
DEPENDS = (
    "libc6, libwayland-client0, libgl1, libffi8, libglvnd0, libglx0, "
    "libx11-6, libxcb1, libxau6, libxdmcp6"
)
VERSION_RE = re.compile(r"^[0-9][0-9A-Za-z.+:~-]*$")
SHA_RE = re.compile(r"^[0-9a-f]{8,40}$")
REPO_ROOT = pathlib.Path(__file__).resolve().parents[1]
DEFAULT_ICONS = REPO_ROOT / "assets" / "icons"
PNG_MAGIC = b"\x89PNG\r\n\x1a\n"

# The desktop entry points at the hicolor theme name "columgo". Every installed
# size comes from the committed source; nothing is generated at build time.
ICON_SIZES = (16, 32, 48, 64, 128, 256, 512)
ICON_PAYLOAD: dict[str, tuple[int, str]] = {
    **{
        f"usr/share/icons/hicolor/{size}x{size}/apps/columgo.png": (
            0o644,
            f"icon-{size}.png",
        )
        for size in ICON_SIZES
    },
    "usr/share/icons/hicolor/scalable/apps/columgo.svg": (0o644, "icon.svg"),
}

# path -> mode; the two binaries are the only executable files in the package
PAYLOAD: dict[str, int] = {
    "usr/bin/columgo": 0o755,
    "usr/bin/columgo-cli": 0o755,
    "usr/share/applications/columgo.desktop": 0o644,
    "usr/share/doc/columgo/changelog.gz": 0o644,
    "usr/share/doc/columgo/copyright": 0o644,
    "usr/share/lintian/overrides/columgo": 0o644,
    "usr/share/man/man1/columgo.1.gz": 0o644,
    "usr/share/man/man1/columgo-cli.1.gz": 0o644,
    **{name: mode for name, (mode, _) in ICON_PAYLOAD.items()},
}
AR_MEMBERS = ("debian-binary", "control.tar.xz", "data.tar.xz")
CONTROL_FIELDS = (
    "Package",
    "Version",
    "Architecture",
    "Maintainer",
    "Depends",
    "Description",
)

DESKTOP = """[Desktop Entry]
Type=Application
Name=ColumGo
Comment=Racing pigeon management for the desktop
Exec=/usr/bin/columgo
Icon=columgo
Terminal=false
Categories=Utility;
"""

MAN_GUI = r""".TH COLUMGO 1 "2026-11-29" "columgo" "User Commands"
.SH NAME
columgo \- racing pigeon management for the desktop
.SH SYNOPSIS
.B columgo
.SH DESCRIPTION
.B columgo
opens the graphical interface for the loft: birds, ancestry, breeding,
races and printable A4 documents. The application works offline and keeps
its data in a local SQLite database.
.SH FILES
.TP
.I ~/.local/share/ColumGo
Default data directory when no portable marker is present.
.SH SEE ALSO
.BR columgo-cli (1)
"""

LINTIAN_OVERRIDE = (
    "# The headless tool is deliberately a static Go binary (CGO_ENABLED=0).\n"
    "columgo: statically-linked-binary\n"
)

MAN_CLI = r""".TH COLUMGO\-CLI 1 "2026-11-29" "columgo" "User Commands"
.SH NAME
columgo\-cli \- headless command line tool for ColumGo
.SH SYNOPSIS
.B columgo-cli
.I command
.RI [ arguments ]
.SH DESCRIPTION
.B columgo-cli
works with the same database as
.B columgo
without a graphical session. It creates documents, manages backups and
reports the application version. Run
.B columgo-cli help
for the available commands.
.SH SEE ALSO
.BR columgo (1)
"""


def expected_version(sha: str) -> str:
    """Derive a Debian version from the commit that produced the binaries."""
    clean = sha.strip().lower()
    if not SHA_RE.fullmatch(clean):
        raise RuntimeError(f"invalid commit sha: {sha!r}")
    return VERSION_PREFIX + clean[:8]


def expected_deb(version: str) -> str:
    return f"{PACKAGE}_{version}_{ARCHITECTURE}.deb"


def check_version(version: str) -> list[str]:
    if not VERSION_RE.fullmatch(version):
        return [f"invalid Debian version {version!r}"]
    return []


def gzip_text(text: str) -> bytes:
    out = io.BytesIO()
    with gzip.GzipFile(fileobj=out, mode="wb", mtime=0, filename="") as stream:
        stream.write(text.encode("utf-8"))
    return out.getvalue()


def changelog_text(version: str, epoch: int) -> str:
    when = datetime.fromtimestamp(epoch, timezone.utc).strftime(
        "%a, %d %b %Y %H:%M:%S +0000"
    )
    return (
        f"{PACKAGE} ({version}) unstable; urgency=low\n\n"
        "  * Native arm64 package built from the CI executables.\n\n"
        f" -- {MAINTAINER}  {when}\n"
    )


def copyright_text(licence: str) -> str:
    body = "\n".join(" " + line for line in licence.rstrip("\n").splitlines())
    return (
        "Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/\n"
        f"Upstream-Name: ColumGo\nSource: {HOMEPAGE}\n\n"
        "Files: *\n"
        "Copyright: 2026 Nuno\n"
        "License: MIT\n"
        + body
        + "\n"
    )


def control_text(version: str) -> str:
    return (
        f"Package: {PACKAGE}\n"
        f"Version: {version}\n"
        f"Architecture: {ARCHITECTURE}\n"
        f"Maintainer: {MAINTAINER}\n"
        f"Homepage: {HOMEPAGE}\n"
        "Section: utils\n"
        "Priority: optional\n"
        f"Depends: {DEPENDS}\n"
        "Description: racing pigeon management for the desktop\n"
        " Offline desktop manager for racing pigeons: birds, pedigrees, breeding,\n"
        " races and printable A4 documents, with a local SQLite database.\n"
    )


def md5sums(files: dict[str, tuple[int, bytes]]) -> bytes:
    lines = []
    for name in sorted(files):
        digest = hashlib.md5(files[name][1]).hexdigest()
        lines.append(f"{digest}  {name}\n")
    return "".join(lines).encode("ascii")


def load_icons(directory: pathlib.Path) -> dict[str, tuple[int, bytes]]:
    """Read the committed icons under their installed hicolor paths."""
    data: dict[str, tuple[int, bytes]] = {}
    for installed, (mode, source) in ICON_PAYLOAD.items():
        path = directory / source
        if not path.is_file():
            raise RuntimeError(f"missing icon source {path}")
        content = path.read_bytes()
        if not content:
            raise RuntimeError(f"empty icon source {path}")
        data[installed] = (mode, content)
    return data


def icon_problems(files: dict[str, tuple[int, bytes]]) -> list[str]:
    """Check that the installed icons are real images at their declared size."""
    problems: list[str] = []
    for installed, (_, source) in ICON_PAYLOAD.items():
        if installed not in files:
            problems.append(f"missing {installed}")
            continue
        content = files[installed][1]
        if source.endswith(".svg"):
            if b"<svg" not in content or b"</svg>" not in content:
                problems.append(f"{installed} is not an SVG icon")
            continue
        if not content.startswith(PNG_MAGIC) or len(content) < 24:
            problems.append(f"{installed} is not a PNG icon")
            continue
        width, height = struct.unpack(">II", content[16:24])
        size = int(source.removeprefix("icon-").removesuffix(".png"))
        if (width, height) != (size, size):
            problems.append(
                f"{installed} is {width}x{height}, want {size}x{size}"
            )
    return problems


def tar_xz(files: dict[str, tuple[int, bytes]], epoch: int) -> bytes:
    """Write a deterministic tar with root-owned files and xz/CRC32."""
    raw = io.BytesIO()
    directories: set[str] = set()
    for name in files:
        parts = name.split("/")
        for index in range(1, len(parts)):
            directories.add("/".join(parts[:index]))
    with tarfile.open(fileobj=raw, mode="w", format=tarfile.USTAR_FORMAT) as tar:
        for name in sorted(directories):
            info = tarfile.TarInfo(name + "/")
            info.type = tarfile.DIRTYPE
            info.mode = 0o755
            info.mtime = epoch
            info.uid = info.gid = 0
            info.uname = info.gname = "root"
            tar.addfile(info)
        for name in sorted(files):
            mode, content = files[name]
            info = tarfile.TarInfo(name)
            info.size = len(content)
            info.mode = mode
            info.mtime = epoch
            info.uid = info.gid = 0
            info.uname = info.gname = "root"
            tar.addfile(info, io.BytesIO(content))
    return lzma.compress(
        raw.getvalue(), format=lzma.FORMAT_XZ, check=lzma.CHECK_CRC32
    )


def ar_member(name: str, content: bytes) -> bytes:
    header = (
        (name + "/").ljust(16)
        + "0".ljust(12)
        + "0".ljust(6)
        + "0".ljust(6)
        + "100644".ljust(8)
        + str(len(content)).ljust(10)
        + "`\n"
    ).encode("ascii")
    if len(header) != 60:
        raise RuntimeError("bad ar header")
    padding = b"\n" if len(content) % 2 else b""
    return header + content + padding


def elf_problems(data: bytes, *, dynamic: bool) -> list[str]:
    """Check the 64-bit little-endian AArch64 executable header and interpreter."""
    if len(data) < 64 or data[:4] != b"\x7fELF":
        return ["not an ELF executable"]
    if data[4] != 2 or data[5] != 1:
        return ["executable is not 64-bit little-endian"]
    if int.from_bytes(data[18:20], "little") != 183:
        return ["executable is not arm64"]
    if int.from_bytes(data[16:18], "little") not in (2, 3):
        return ["not an executable ELF image"]
    offset = int.from_bytes(data[32:40], "little")
    entry_size = int.from_bytes(data[54:56], "little")
    count = int.from_bytes(data[56:58], "little")
    if count and (offset < 64 or entry_size < 56):
        return ["bad ELF program headers"]
    interpreters = 0
    for index in range(count):
        start = offset + index * entry_size
        if start + 56 > len(data):
            return ["truncated ELF program headers"]
        if int.from_bytes(data[start : start + 4], "little") == 3:
            interpreters += 1
    if dynamic and interpreters != 1:
        return ["graphical executable is not dynamically linked"]
    if not dynamic and interpreters:
        return ["command line executable is not statically linked"]
    return []


def read_inputs(args: argparse.Namespace) -> tuple[str, dict[str, bytes]]:
    version = expected_version(args.sha)
    problems = check_version(version)
    if problems:
        raise RuntimeError("; ".join(problems))
    out = pathlib.Path(args.out)
    if out.name != expected_deb(version):
        raise RuntimeError(f"package name {out.name!r}, want {expected_deb(version)!r}")
    gui = pathlib.Path(args.gui).read_bytes()
    cli = pathlib.Path(args.cli).read_bytes()
    licence = pathlib.Path(args.licence).read_text(encoding="utf-8")
    problems = elf_problems(gui, dynamic=True)
    problems += [p.replace("executable", "command line executable") for p in elf_problems(cli, dynamic=False)]
    if problems:
        raise RuntimeError("; ".join(problems))
    if "MIT" not in licence:
        raise RuntimeError("licence file does not contain the MIT licence")
    return version, {
        "gui": gui,
        "cli": cli,
        "licence": licence.encode("utf-8"),
        "icons": load_icons(pathlib.Path(args.icons)),
    }


def make(args: argparse.Namespace) -> None:
    version, inputs = read_inputs(args)
    epoch = args.epoch if args.epoch is not None else int(datetime.now(timezone.utc).timestamp())
    licence = inputs["licence"].decode("utf-8")
    data: dict[str, tuple[int, bytes]] = {
        "usr/bin/columgo": (0o755, inputs["gui"]),
        "usr/bin/columgo-cli": (0o755, inputs["cli"]),
        "usr/share/applications/columgo.desktop": (0o644, DESKTOP.encode("utf-8")),
        "usr/share/doc/columgo/changelog.gz": (
            0o644,
            gzip_text(changelog_text(version, epoch)),
        ),
        "usr/share/doc/columgo/copyright": (0o644, copyright_text(licence).encode("utf-8")),
        "usr/share/lintian/overrides/columgo": (0o644, LINTIAN_OVERRIDE.encode("utf-8")),
        "usr/share/man/man1/columgo.1.gz": (0o644, gzip_text(MAN_GUI)),
        "usr/share/man/man1/columgo-cli.1.gz": (0o644, gzip_text(MAN_CLI)),
    }
    data.update(inputs["icons"])
    control: dict[str, tuple[int, bytes]] = {
        "control": (0o644, control_text(version).encode("utf-8")),
        "md5sums": (0o644, md5sums(data)),
    }
    out = pathlib.Path(args.out)
    out.parent.mkdir(parents=True, exist_ok=True)
    archive = (
        b"!<arch>\n"
        + ar_member(AR_MEMBERS[0], b"2.0\n")
        + ar_member(AR_MEMBERS[1], tar_xz(control, epoch))
        + ar_member(AR_MEMBERS[2], tar_xz(data, epoch))
    )
    out.write_bytes(archive)
    print(out)


def read_ar(blob: bytes) -> dict[str, bytes]:
    if not blob.startswith(b"!<arch>\n"):
        raise RuntimeError("not an ar archive")
    members: dict[str, bytes] = {}
    position = 8
    while position < len(blob):
        if position + 60 > len(blob):
            raise RuntimeError("truncated ar header")
        header = blob[position : position + 60]
        if header[58:60] != b"`\n":
            raise RuntimeError("bad ar header magic")
        name = header[:16].decode("ascii").strip().rstrip("/")
        size_text = header[48:58].decode("ascii").strip()
        if not size_text.isdigit():
            raise RuntimeError("bad ar member size")
        size = int(size_text)
        start = position + 60
        if start + size > len(blob):
            raise RuntimeError("truncated ar member")
        members[name] = blob[start : start + size]
        position = start + size + (size % 2)
    return members


def read_tar(blob: bytes) -> dict[str, tuple[int, bytes]]:
    raw = lzma.decompress(blob)
    files: dict[str, tuple[int, bytes]] = {}
    with tarfile.open(fileobj=io.BytesIO(raw), mode="r:") as tar:
        for item in tar.getmembers():
            if not item.isfile():
                continue
            stream = tar.extractfile(item)
            if stream is None:
                raise RuntimeError(f"cannot read {item.name}")
            files[item.name] = (item.mode, stream.read())
    return files


def parse_control(text: str) -> dict[str, str]:
    fields: dict[str, str] = {}
    last = ""
    for line in text.splitlines():
        if line.startswith(" ") and last:
            fields[last] += "\n" + line[1:]
        elif ": " in line:
            key, value = line.split(": ", 1)
            fields[key] = value
            last = key
        else:
            raise RuntimeError(f"bad control line: {line!r}")
    return fields


def manifest_problems(files: dict[str, tuple[int, bytes]]) -> list[str]:
    problems: list[str] = []
    for name, mode in PAYLOAD.items():
        if name not in files:
            problems.append(f"missing {name}")
        elif files[name][0] & 0o777 != mode:
            problems.append(f"bad mode for {name}: {oct(files[name][0] & 0o777)}")
    for name in sorted(set(files) - set(PAYLOAD)):
        problems.append(f"unexpected {name!r}")
    for name in sorted(files):
        if name.startswith("/") or ".." in name.split("/") or name.startswith("."):
            problems.append(f"unsafe path {name!r}")
    return problems


def control_problems(fields: dict[str, str], version: str) -> list[str]:
    problems: list[str] = []
    for key in CONTROL_FIELDS:
        if key not in fields or not fields[key].strip():
            problems.append(f"missing control field {key}")
    if fields.get("Package") != PACKAGE:
        problems.append(f"package is {fields.get('Package')!r}, want {PACKAGE!r}")
    if fields.get("Version") != version:
        problems.append(f"version is {fields.get('Version')!r}, want {version!r}")
    if fields.get("Architecture") != ARCHITECTURE:
        problems.append(f"architecture is {fields.get('Architecture')!r}, want {ARCHITECTURE!r}")
    if not re.search(r"<[^@\s]+@[^@\s]+\.[^@\s]+>", fields.get("Maintainer", "")):
        problems.append("maintainer has no valid address")
    if not fields.get("Description", "").count("\n"):
        problems.append("description has no extended part")
    return problems


def md5_problems(summary: bytes, files: dict[str, tuple[int, bytes]]) -> list[str]:
    problems: list[str] = []
    lines = summary.decode("ascii", errors="replace").splitlines()
    if not lines:
        return ["empty md5sums control file"]
    for line in lines:
        match = re.fullmatch(r"([0-9a-f]{32})  (\S+)", line)
        if not match:
            problems.append(f"bad md5sums line: {line!r}")
            continue
        digest, name = match.groups()
        if name not in files:
            problems.append(f"md5sums names missing file {name!r}")
        elif hashlib.md5(files[name][1]).hexdigest() != digest:
            problems.append(f"md5 mismatch for {name}")
    if {line.split("  ", 1)[1] for line in lines if "  " in line} != set(files):
        problems.append("md5sums does not cover the payload")
    return problems


def text_problems(files: dict[str, tuple[int, bytes]], version: str) -> list[str]:
    problems: list[str] = []
    desktop = files.get("usr/share/applications/columgo.desktop", (0, b""))[1].decode(
        "utf-8", errors="replace"
    )
    for key in (
        "Type=Application",
        "Exec=/usr/bin/columgo",
        "Icon=columgo",
        "Terminal=false",
    ):
        if key not in desktop:
            problems.append(f"desktop entry is missing {key!r}")
    for name in ("usr/share/man/man1/columgo.1.gz", "usr/share/man/man1/columgo-cli.1.gz"):
        if name not in files:
            continue
        man = gzip.decompress(files[name][1]).decode("utf-8", errors="replace")
        if ".TH " not in man or ".SH NAME" not in man or ".SH DESCRIPTION" not in man:
            problems.append(f"{name} is not a manual page")
    if "usr/share/doc/columgo/changelog.gz" in files:
        log = gzip.decompress(files["usr/share/doc/columgo/changelog.gz"][1])
        text = log.decode("utf-8", errors="replace")
        if version not in text or " -- " not in text:
            problems.append("Debian changelog is incomplete")
    if "usr/share/doc/columgo/copyright" in files:
        notice = files["usr/share/doc/columgo/copyright"][1].decode("utf-8", errors="replace")
        for key in ("Format: https://www.debian.org/doc/packaging-manuals/", "License: MIT"):
            if key not in notice:
                problems.append(f"copyright file is missing {key!r}")
    return problems


def unpack(deb: pathlib.Path) -> tuple[dict[str, bytes], dict[str, tuple[int, bytes]], dict[str, tuple[int, bytes]]]:
    members = read_ar(deb.read_bytes())
    if set(members) != set(AR_MEMBERS):
        raise RuntimeError(f"bad ar members: {sorted(members)}")
    if members[AR_MEMBERS[0]] != b"2.0\n":
        raise RuntimeError("unsupported Debian binary format")
    control_tar = read_tar(members[AR_MEMBERS[1]])
    data_tar = read_tar(members[AR_MEMBERS[2]])
    return members, control_tar, data_tar


def check(args: argparse.Namespace) -> int:
    version = expected_version(args.sha)
    members, control_tar, data_tar = unpack(pathlib.Path(args.deb))
    control = parse_control(control_tar["control"][1].decode("utf-8", errors="replace"))
    problems = control_problems(control, version)
    problems += manifest_problems(data_tar)
    problems += md5_problems(control_tar["md5sums"][1], data_tar)
    problems += text_problems(data_tar, version)
    problems += icon_problems(data_tar)
    for installed, (_, content) in load_icons(pathlib.Path(args.icons)).items():
        if installed in data_tar and data_tar[installed][1] != content:
            problems.append(f"{installed} differs from the source icon")
    problems += elf_problems(data_tar["usr/bin/columgo"][1], dynamic=True)
    problems += [
        p.replace("executable", "command line executable")
        for p in elf_problems(data_tar["usr/bin/columgo-cli"][1], dynamic=False)
    ]
    if args.gui:
        want = pathlib.Path(args.gui).read_bytes()
        if data_tar["usr/bin/columgo"][1] != want:
            problems.append("graphical executable differs from the CI build")
    if args.cli:
        want = pathlib.Path(args.cli).read_bytes()
        if data_tar["usr/bin/columgo-cli"][1] != want:
            problems.append("command line executable differs from the CI build")
    for problem in problems:
        print(problem, file=sys.stderr)
    if problems:
        return 1
    print(f"{PACKAGE} {version} {ARCHITECTURE}: ok")
    return 0


def check_root(args: argparse.Namespace) -> int:
    root = pathlib.Path(args.root)
    files: dict[str, tuple[int, bytes]] = {}
    for name in PAYLOAD:
        path = root / name
        if not path.is_file():
            continue
        files[name] = (path.stat().st_mode, path.read_bytes())
    problems = manifest_problems(files)
    for installed, (_, content) in load_icons(pathlib.Path(args.icons)).items():
        if installed in files and files[installed][1] != content:
            problems.append(f"installed {installed} differs from the source icon")
    if args.gui and "usr/bin/columgo" in files:
        if files["usr/bin/columgo"][1] != pathlib.Path(args.gui).read_bytes():
            problems.append("installed graphical executable differs from CI build")
    if args.cli and "usr/bin/columgo-cli" in files:
        if files["usr/bin/columgo-cli"][1] != pathlib.Path(args.cli).read_bytes():
            problems.append("installed command line executable differs from CI build")
    for problem in problems:
        print(problem, file=sys.stderr)
    if problems:
        return 1
    print("installed tree: ok")
    return 0


def fake_elf(*, dynamic: bool, machine: int = 183, class_: int = 2) -> bytes:
    """Minimal ELF image for the architecture checks, without a compiler."""
    header = bytearray(64)
    header[:4] = b"\x7fELF"
    header[4] = class_
    header[5] = 1
    header[16:18] = (3 if dynamic else 2).to_bytes(2, "little")
    header[18:20] = machine.to_bytes(2, "little")
    header[32:40] = (64).to_bytes(8, "little")
    header[54:56] = (56).to_bytes(2, "little")
    header[56:58] = (1 if dynamic else 0).to_bytes(2, "little")
    program = bytearray(56)
    if dynamic:
        program[:4] = (3).to_bytes(4, "little")
    return bytes(header + program)


def self_test() -> None:
    """Typical, boundary and invalid cases of the package contract."""
    with tempfile.TemporaryDirectory() as tmp:
        root = pathlib.Path(tmp)
        gui = fake_elf(dynamic=True)
        cli = fake_elf(dynamic=False)
        (root / "gui").write_bytes(gui)
        (root / "cli").write_bytes(cli)
        licence = root / "LICENSE"
        licence.write_text("MIT License\n\nPermission is hereby granted.\n", encoding="utf-8")
        version = expected_version("1234abcdef012345")
        if version != "0.1.0+1234abcd":
            raise SystemExit(f"self-test failed: version {version}")
        out = root / "dist" / expected_deb(version)
        make(
            argparse.Namespace(
                sha="1234abcdef012345",
                gui=str(root / "gui"),
                cli=str(root / "cli"),
                licence=str(licence),
                icons=str(DEFAULT_ICONS),
                epoch=int(datetime(2026, 11, 29, tzinfo=timezone.utc).timestamp()),
                out=str(out),
            )
        )
        members, control_tar, data_tar = unpack(out)
        if set(members) != set(AR_MEMBERS) or members["debian-binary"] != b"2.0\n":
            raise SystemExit("self-test failed: bad ar members")
        fields = parse_control(control_tar["control"][1].decode())
        if control_problems(fields, version) or manifest_problems(data_tar):
            raise SystemExit("self-test failed: valid package rejected")
        if md5_problems(control_tar["md5sums"][1], data_tar):
            raise SystemExit("self-test failed: checksums rejected")
        check_result = check(
            argparse.Namespace(
                sha="1234abcdef012345",
                deb=str(out),
                gui=str(root / "gui"),
                cli=str(root / "cli"),
                icons=str(DEFAULT_ICONS),
            )
        )
        if check_result != 0:
            raise SystemExit("self-test failed: check rejected valid package")
        if icon_problems(data_tar):
            raise SystemExit("self-test failed: installed icons rejected")

        installed = root / "installed"
        for name, (mode, content) in data_tar.items():
            path = installed / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(content)
            path.chmod(mode)
        if check_root(
            argparse.Namespace(
                root=str(installed),
                gui=str(root / "gui"),
                cli=str(root / "cli"),
                icons=str(DEFAULT_ICONS),
            )
        ) != 0:
            raise SystemExit("self-test failed: installed tree rejected")

        try:
            expected_version("abc1234")
        except RuntimeError:
            pass
        else:
            raise SystemExit("self-test failed: short sha accepted")
        if check_version("not a version") != ["invalid Debian version 'not a version'"]:
            raise SystemExit("self-test failed: bad version accepted")
        if not elf_problems(gui, dynamic=False):
            raise SystemExit("self-test failed: interpreter not detected")
        if elf_problems(cli, dynamic=False):
            raise SystemExit("self-test failed: static binary rejected")
        if not elf_problems(fake_elf(dynamic=True, machine=62), dynamic=True):
            raise SystemExit("self-test failed: wrong architecture accepted")
        if not elf_problems(fake_elf(dynamic=True, class_=1), dynamic=True):
            raise SystemExit("self-test failed: wrong ELF class accepted")
        extra = dict(data_tar)
        extra["usr/bin/old-binary"] = (0o755, b"old")
        if not any("unexpected" in p for p in manifest_problems(extra)):
            raise SystemExit("self-test failed: extra file accepted")
        missing = dict(data_tar)
        missing.pop("usr/share/doc/columgo/copyright")
        if not any("missing" in p for p in manifest_problems(missing)):
            raise SystemExit("self-test failed: missing copyright accepted")
        wrong_mode = dict(data_tar)
        wrong_mode["usr/bin/columgo"] = (0o644, gui)
        if not any("bad mode" in p for p in manifest_problems(wrong_mode)):
            raise SystemExit("self-test failed: wrong mode accepted")
        bad_icon = dict(data_tar)
        bad_icon["usr/share/icons/hicolor/256x256/apps/columgo.png"] = (
            0o644,
            b"not a png",
        )
        if not icon_problems(bad_icon):
            raise SystemExit("self-test failed: broken icon accepted")
        wrong_size = dict(data_tar)
        png = bytearray(data_tar["usr/share/icons/hicolor/16x16/apps/columgo.png"][1])
        struct.pack_into(">II", png, 16, 32, 32)
        wrong_size["usr/share/icons/hicolor/16x16/apps/columgo.png"] = (0o644, bytes(png))
        if not any("32x32" in p for p in icon_problems(wrong_size)):
            raise SystemExit("self-test failed: wrong icon size accepted")
        no_icon = dict(data_tar)
        no_icon["usr/share/applications/columgo.desktop"] = (
            0o644,
            DESKTOP.replace("Icon=columgo\n", "").encode("utf-8"),
        )
        if not any("Icon=columgo" in p for p in text_problems(no_icon, version)):
            raise SystemExit("self-test failed: desktop entry without icon accepted")
        bad_fields = dict(fields)
        bad_fields["Architecture"] = "amd64"
        if not any("architecture" in p for p in control_problems(bad_fields, version)):
            raise SystemExit("self-test failed: wrong architecture accepted")
        bad_md5 = control_tar["md5sums"][1].replace(b"  usr/bin", b"  usr/oldbin")
        if not md5_problems(bad_md5, data_tar):
            raise SystemExit("self-test failed: bad checksums accepted")


def parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(description=__doc__)
    commands = p.add_subparsers(dest="command", required=True)

    pack = commands.add_parser("make", help="write the fixed-manifest Debian package")
    pack.add_argument("--gui", required=True)
    pack.add_argument("--cli", required=True)
    pack.add_argument("--licence", required=True)
    pack.add_argument("--icons", default=str(DEFAULT_ICONS))
    pack.add_argument("--sha", required=True)
    pack.add_argument("--out", required=True)
    pack.add_argument("--epoch", type=int, default=None)

    verify = commands.add_parser("check", help="verify package metadata and payload")
    verify.add_argument("--deb", required=True)
    verify.add_argument("--sha", required=True)
    verify.add_argument("--gui")
    verify.add_argument("--cli")
    verify.add_argument("--icons", default=str(DEFAULT_ICONS))

    root = commands.add_parser("check-root", help="verify an installed tree")
    root.add_argument("--root", required=True)
    root.add_argument("--gui")
    root.add_argument("--cli")
    root.add_argument("--icons", default=str(DEFAULT_ICONS))

    return p


def main(argv: list[str] | None = None) -> int:
    argv = sys.argv[1:] if argv is None else argv
    if argv == ["--self-test"]:
        self_test()
        print("debian package: self-test ok")
        return 0
    args = parser().parse_args(argv)
    if args.command == "make":
        make(args)
        return 0
    if args.command == "check":
        return check(args)
    if args.command == "check-root":
        return check_root(args)
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
