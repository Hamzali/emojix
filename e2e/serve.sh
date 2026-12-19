#!/usr/bin/env bash
# Build emojix and serve it on a fresh database.
# usage: serve.sh PORT [serve flags, e.g. -turn 20s]
set -euo pipefail

port=$1
shift
dir=$(cd "$(dirname "$0")" && pwd)
run="$dir/.tmp/$port"

rm -rf "$run"
mkdir -p "$run"
cd "$dir/.." # templates, static files and migrations are read from the repo root
go build -o "$run/emojix" ./cmd/emojix
"$run/emojix" migrate fresh -db "$run/emojix.db"
echo "server log: $run/server.log"
# exec: the caller's PID becomes the server, so stopping it needs one signal.
exec "$run/emojix" serve -addr "127.0.0.1:$port" -db "$run/emojix.db" "$@" 2>"$run/server.log"
