#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

PROCFILE="Procfile"
for arg in "$@"; do
  case "$arg" in
    --with-temporal) PROCFILE="Procfile.temporal" ;;
  esac
done

exec goreman -f "$PROCFILE" start
