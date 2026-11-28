#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Download the artefacts of the latest green CI run into the applications
# folder. Usage: scripts/fetch-apps.sh [run-id]
set -euo pipefail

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
  Linux-aarch64) pattern='ColumGo-linux-arm64' ;;
  Linux-x86_64)  pattern='ColumGo-linux-arm64' ;;
  *)             pattern='ColumGo-windows-amd64' ;;
esac

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "run $run -> $tmp"
gh run download "$run" --repo "$REPO" --dir "$tmp" --pattern "$pattern"

mkdir -p "$APPS"
installed=0
for file in "$tmp/$pattern"/*; do
  [ -f "$file" ] || continue
  case "$(basename "$file")" in
    columgo|columgo-cli|ColumGo.exe|columgo-cli.exe)
      install -m 0755 "$file" "$APPS/"
      echo "installed $APPS/$(basename "$file")"
      installed=$((installed + 1))
      ;;
    *.pdf)
      cp "$file" "$APPS/columgo-sample-pedigree.pdf"
      ;;
  esac
done

if [ "$installed" -eq 0 ]; then
  echo "no executable found in $pattern" >&2
  exit 1
fi
