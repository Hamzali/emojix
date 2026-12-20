#!/usr/bin/env bash
# Run the game at home for phones on the same Wi-Fi. Ctrl-C stops it.
# usage: ./home.sh   (HOME_PORT=9000, HOME_DATA=~/.local/share/emojix)
set -euo pipefail
cd "$(dirname "$(realpath "$0")")"

port=${HOME_PORT:-9000}
[[ $port =~ ^[0-9]+$ ]] || { echo "HOME_PORT must be a number, got '$port'" >&2; exit 2; }
data=${HOME_DATA:-${XDG_DATA_HOME:-$HOME/.local/share}/emojix}
db=$data/family.db

if [ -n "$(ss -tlnH "( sport = :$port )")" ]; then
  # Not by opening a page: that would add a player.
  if curl -sf -m 3 -o /dev/null "http://127.0.0.1:$port/healthz"; then
    echo "already running on port $port"; exit 0
  fi
  echo "port $port is used by another program" >&2; exit 1
fi

umask 077 # names and own words are private
mkdir -p "$data/backups"
exec 9>"$data/lock" # held until the server stops
flock -n 9 || { echo "already running with this database, on another port" >&2; exit 1; }
go build -o "$data/emojix" ./cmd/emojix

# The new version may change the database, so keep the last 10 from before.
if [ -s "$db" ]; then
  if [ "$(sqlite3 "$db" 'PRAGMA quick_check' 2>&1)" != ok ]; then
    echo "$db is damaged. Nothing was changed; good copies are in $data/backups" >&2; exit 1
  fi
  backup=$data/backups/family-$(date +%F-%H%M%S).db
  sqlite3 "$db" ".backup '$backup'"
  echo "backup: $backup"
  find "$data/backups" -name 'family-*.db' | sort -r | tail -n +11 | xargs -r -d '\n' rm --
fi

echo "database: $db"
exec "$data/emojix" serve -addr "0.0.0.0:$port" -db "$db"
