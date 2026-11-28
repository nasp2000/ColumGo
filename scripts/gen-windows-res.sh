#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Regenerate the Windows resource that carries the pigeon icon and the
# per-monitor DPI manifest inside ColumGo.exe. The generated .syso is
# committed so the build needs nothing extra.
#
#   ./scripts/gen-windows-res.sh
set -euo pipefail
cd "$(dirname "$0")/.."

python3 - <<'PY'
from PIL import Image
im = Image.open("assets/icons/icon-1024.png").convert("RGBA")
im.save("assets/icons/icon.ico", sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)])
PY

go run github.com/akavel/rsrc@latest \
  -arch amd64 \
  -ico assets/icons/icon.ico \
  -manifest assets/windows/columgo.exe.manifest \
  -o cmd/columgo/rsrc_windows_amd64.syso

echo "wrote cmd/columgo/rsrc_windows_amd64.syso"
