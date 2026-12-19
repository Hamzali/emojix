#!/usr/bin/env bash
# Build emojix and serve it on a fresh database.
# usage: serve.sh PORT [serve flags, e.g. -turn 20s]
set -euo pipefail

port=${1:-}
# The port becomes part of a folder that is deleted below.
[[ $port =~ ^[0-9]+$ ]] || { echo "port must be a number, got '$port'" >&2; exit 2; }
shift
dir=$(cd "$(dirname "$0")" && pwd)
run="$dir/.tmp/$port"

rm -rf "$run"
mkdir -p "$run"
cd "$dir/.."
go build -o "$run/emojix" ./cmd/emojix
echo "server log: $run/server.log"
# exec: the caller's PID becomes the server, so stopping it needs one signal.
exec "$run/emojix" serve -addr "127.0.0.1:$port" -db "$run/emojix.db" "$@" 2>"$run/server.log"
