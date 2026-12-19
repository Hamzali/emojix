#!/usr/bin/env bash
# Play emojix by hand: one server, one real browser session per player.
# usage: play.sh start [players=2] [extra serve flags] | play.sh stop
set -euo pipefail

# playwright-cli finds its config and its sessions through the current folder.
cd "$(dirname "$0")"
port=${PLAY_PORT:-9114}
url="http://127.0.0.1:$port"
state=".tmp/play-$port" # server pid + sessions opened, so stop closes only those

cli() { playwright-cli -s="$1" "${@:2}"; }

stop() {
  [ -d "$state" ] || { echo "nothing to stop on port $port"; return; }
  while read -r session; do cli "$session" close || true; done <"$state/sessions"
  pid=$(cat "$state/pid")
  # A recycled pid could be anything: only kill our own binary.
  if ps -o args= -p "$pid" 2>/dev/null | grep -q "/.tmp/$port/emojix serve"; then kill "$pid"; fi
  rm -rf "$state"
  echo "stopped"
}

start() {
  local players=2
  if [[ ${1:-} =~ ^[0-9]+$ ]]; then players=$1; shift; fi
  command -v playwright-cli >/dev/null || { echo "install it first: npm install -g @playwright/cli" >&2; exit 1; }
  [ ! -d "$state" ] || { echo "already running, use: $0 stop" >&2; exit 1; }
  if curl -s -o /dev/null "$url/static/style/base.css"; then echo "port $port is taken, set PLAY_PORT" >&2; exit 1; fi

  mkdir -p "$state"
  touch "$state/sessions"
  trap 'stop' ERR INT TERM # do not leave half a game behind
  # Slower than the test suite: a person has to pick and type.
  ./serve.sh "$port" -turn 120s -pick 60s -gap 3s "$@" >"$state/start.log" 2>&1 &
  echo $! >"$state/pid"
  until curl -sf -o /dev/null "$url/static/style/base.css"; do
    kill -0 "$(cat "$state/pid")" 2>/dev/null || { cat "$state/start.log" ".tmp/$port/server.log" >&2 || true; stop; exit 1; }
    sleep 0.2
  done

  local game=$url
  for i in $(seq "$players"); do
    local session="emojix-$port-p$i"
    echo "$session" >>"$state/sessions"
    cli "$session" open "$game" >/dev/null
    if [ "$i" = 1 ]; then
      cli "$session" click "getByRole('button', { name: 'New game' })" >/dev/null
      game=$(cli "$session" --raw eval "location.href" | tr -d '"')
    fi
  done
  trap - ERR INT TERM

  cat <<EOF
Game:    $game
Log:     $PWD/.tmp/$port/server.log
Players: $(paste -sd' ' "$state/sessions")

Run these from $PWD (the first player tells first):
  s=emojix-$port-p1
  playwright-cli -s=\$s snapshot                              # what the player sees, with element refs
  playwright-cli -s=\$s click "form[action\$='/pick'] button >> nth=0"
  playwright-cli -s=emojix-$port-p2 fill "#guess-input" "cat" --submit
  playwright-cli -s=\$s screenshot
  playwright-cli -s=\$s resize 390 844                        # phone size
  playwright-cli show                                       # watch all players live
  ./play.sh stop
EOF
}

case ${1:-} in
  start) start "${@:2}" ;;
  stop) stop ;;
  *) sed -n '2,3s/^# //p' "$0" >&2; exit 2 ;;
esac
