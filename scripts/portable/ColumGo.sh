#!/bin/sh
# SPDX-License-Identifier: MIT
# Starts the portable ColumGo package from its own folder.
cd "$(dirname "$0")" || exit 1
exec ./columgo "$@"
