#!/usr/bin/env bash
set -euo pipefail

mode="$1"
shift
case "$mode" in
  wal) port=8081 ;;
  delete) port=8082 ;;
  *) echo "usage: $0 wal|delete [load flags]" >&2; exit 2 ;;
esac

cd "$(dirname "$0")/.."
mkdir -p bin data results
rm -f "data/$mode.db" "data/$mode.db-wal" "data/$mode.db-shm" "data/$mode.db-journal"

go build -o bin/api ./cmd/api
go build -o bin/load ./cmd/load

bin/api -journal "$mode" -db "data/$mode.db" -addr "127.0.0.1:$port" &
api_pid=$!
trap 'kill "$api_pid" 2>/dev/null; wait "$api_pid" 2>/dev/null || true' EXIT

bin/load -url "http://127.0.0.1:$port" -label "$mode" -out "results/$mode.json" "$@"
