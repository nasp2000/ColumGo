#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Download the artefacts of the latest green CI run into the applications
# folder. Both platforms publish a fixed-manifest portable zip with the
# executables; it is extracted and verified before anything is installed.
# Usage: scripts/fetch-apps.sh [run-id]
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
REPO="${COLUMGO_REPO:-nasp2000/ColumGo}"
APPS="${APPS_DIR:-$HOME/Code/Apps}"

run="${1:-}"
if [ -z "$run" ]; then
  run="$(gh run list --repo "$REPO" --branch main --status success \
    --limit 1 --json databaseId --jq '.[0].databaseId')"
fi
if [ -z "$run" ] || [ "$run" = "null" ]; then
  echo "no successful run found" >&2
  exit 1
fi

case "$(uname -s)-$(uname -m)" in
  Linux-x86_64|Linux-amd64) pattern='ColumGo-linux-amd64-zip*'; platform='linux-amd64' ;;
  Linux-aarch64|Linux-arm64) pattern='ColumGo-linux-arm64-zip*'; platform='linux-arm64' ;;
  *)       pattern='ColumGo-windows-amd64'; platform='windows' ;;
esac

if ! command -v python3 >/dev/null 2>&1; then
  echo "python3 is required to unpack the portable package" >&2
  exit 1
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "run $run -> $tmp"
gh run download "$run" --repo "$REPO" --dir "$tmp" --pattern "$pattern"

root="$tmp/extract"
found=0
while IFS= read -r archive; do
  python3 "$here/package-portable.py" --platform "$platform" extract \
    --zip "$archive" --dir "$root"
  found=$((found + 1))
done < <(find "$tmp" -type f -name '*.zip' | sort)
if [ "$found" -eq 0 ]; then
  echo "no portable zip found in $pattern" >&2
  exit 1
fi

mkdir -p "$APPS"
installed=0
for file in "$root"/*; do
  [ -f "$file" ] || continue
  case "$(basename "$file")" in
    columgo|columgo-cli|ColumGo.exe|columgo-cli.exe)
      install -m 0755 "$file" "$APPS/"
      echo "installed $APPS/$(basename "$file")"
      installed=$((installed + 1))
      ;;
  esac
done

if [ "$installed" -eq 0 ]; then
  echo "no executable found in $pattern" >&2
  exit 1
fi

sample="$(find "$tmp" -type f -name 'pedigree.pdf' | head -1)"
if [ -n "$sample" ]; then
  cp "$sample" "$APPS/columgo-sample-pedigree.pdf"
  echo "installed $APPS/columgo-sample-pedigree.pdf"
fi
