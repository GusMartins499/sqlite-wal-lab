#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

for mode in delete wal; do
  echo "==> $mode"
  ./scripts/run.sh "$mode" "$@" > /dev/null
done

echo
go run ./cmd/compare results/delete.json results/wal.json
