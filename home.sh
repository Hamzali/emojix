#!/usr/bin/env bash
set -euo pipefail
for arg in "$@"; do
  [[ $arg =~ ^--?(addr|db)(=|$) ]] && { echo "usage: [HOME_PORT=9000] [HOME_DATA=~/.local/share/emojix] ./home.sh [serve flags like -rounds 3 -turn 90s]" >&2; exit 2; }
done
cd "$(dirname "$(realpath "$0")")"

port=${HOME_PORT:-9000}
[[ $port =~ ^[0-9]+$ ]] || { echo "HOME_PORT must be a number, got '$port'" >&2; exit 2; }
data=${HOME_DATA:-${XDG_DATA_HOME:-$HOME/.local/share}/emojix}
db=$data/family.db
password_file=$data/admin-password
backups_to_keep=10

if [ -n "$(ss -tlnH "( sport = :$port )")" ]; then
  if curl -sf -m 3 -o /dev/null "http://127.0.0.1:$port/healthz"; then
    echo "already running on port $port"
    [ $# = 0 ] || { echo "$* not applied: stop it first to change the settings" >&2; exit 1; }
    exit 0
  fi
  echo "port $port is used by another program" >&2; exit 1
fi

umask 077
mkdir -p "$data/backups"
exec 9>"$data/lock"
flock -n 9 || { echo "already running with this database, on another port" >&2; exit 1; }
[ -s "$password_file" ] || head -c 18 /dev/urandom | base64 | tr '+/' '-_' >"$password_file"
go build -o "$data/emojix" ./cmd/emojix

if [ -s "$db" ]; then
  if [ "$(sqlite3 "$db" 'PRAGMA quick_check' 2>&1)" != ok ]; then
    echo "$db is damaged. Nothing was changed; good copies are in $data/backups" >&2; exit 1
  fi
  backup=$data/backups/family-$(date +%F-%H%M%S).db
  sqlite3 "$db" ".backup '$backup'"
  echo "backup: $backup"
  find "$data/backups" -name 'family-*.db' | sort -r | tail -n +$((backups_to_keep + 1)) | xargs -r -d '\n' rm --
fi

echo "database: $db"
echo "admin: http://localhost:$port/admin, password in $password_file"
exec "$data/emojix" serve -addr "0.0.0.0:$port" -db "$db" -admin-password-file "$password_file" "$@"
