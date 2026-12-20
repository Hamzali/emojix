#!/usr/bin/env bash
set -euo pipefail

port=${1:-}
[[ $port =~ ^[0-9]+$ ]] || { echo "port must be a number, got '$port'" >&2; exit 2; }
shift
dir=$(cd "$(dirname "$0")" && pwd)
run="$dir/.tmp/$port"

rm -rf "$run"
mkdir -p "$run"
cd "$dir/.."
go build -o "$run/emojix" ./cmd/emojix
echo "server log: $run/server.log"
echo "e2e admin password" >"$run/admin-password"
exec "$run/emojix" serve -addr "127.0.0.1:$port" -db "$run/emojix.db" -admin-password-file "$run/admin-password" "$@" 2>"$run/server.log"
