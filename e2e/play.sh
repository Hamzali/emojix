#!/usr/bin/env bash
# Play emojix by hand: one server, one real browser session per player.
# usage: play.sh start [players=2] [extra serve flags] | play.sh stop
set -euo pipefail

# playwright-cli finds its config and its sessions through the current folder.
cd "$(dirname "$0")"
port=${PLAY_PORT:-9114}
[[ $port =~ ^[0-9]+$ ]] || { echo "PLAY_PORT must be a number, got '$port'" >&2; exit 2; }
url="http://127.0.0.1:$port"
state=".tmp/play-$port" # server pid + sessions opened, so stop closes only those

cli() { playwright-cli -s="$1" "${@:2}"; }

# A recycled pid could be anything: ours is this folder's serve.sh, which turns
# into the server once it is built.
ours() {
  case $(ps -o args= -p "$1" 2>/dev/null) in
    "bash $PWD/serve.sh $port "* | "$PWD/.tmp/$port/emojix serve "*) ;;
    *) return 1 ;;
  esac
}

stop() {
  [ -d "$state" ] || { echo "nothing to stop on port $port"; return; }
  local pid
  for _ in $(seq 10); do # a server started this instant needs a moment to show up
    pid=$(cat "$state/pid" 2>/dev/null || true)
    if [ -z "$pid" ] || ! ours "$pid"; then sleep 0.1; continue; fi
    kill -- "-$pid" || true # the group: the compiler runs next to serve.sh
    for _ in $(seq 100); do ours "$pid" || break 2; sleep 0.1; done
    echo "server $pid does not stop, try again" >&2
    return 1
  done
  # After the server: start relies on this order to notice it is being stopped.
  while read -r session; do cli "$session" close || true; done <"$state/sessions"
  rm -rf "$state"
  echo "stopped"
}

# The end of a start that did not make it. A stop from another terminal may have
# missed a browser that was just opening.
opened=()
abort() {
  stop
  for session in "${opened[@]}"; do cli "$session" close >/dev/null 2>&1 || true; done
}

start() {
  local players=2
  if [[ ${1:-} =~ ^[0-9]+$ ]]; then players=$1; shift; fi
  command -v playwright-cli >/dev/null || { echo "install it first: npm install -g @playwright/cli" >&2; exit 1; }
  [ ! -d "$state" ] || { echo "already running, use: $0 stop" >&2; exit 1; }
  if curl -s -o /dev/null "$url/static/style/base.css"; then echo "port $port is taken, set PLAY_PORT" >&2; exit 1; fi

  mkdir -p "$state"
  touch "$state/sessions"
  trap abort EXIT # do not leave half a game behind
  trap 'exit 130' INT TERM HUP
  # Slower than the test suite: a person has to pick and type.
  set -m # its own process group, see stop
  "$PWD/serve.sh" "$port" -turn 120s -pick 60s -gap 3s "$@" >"$state/start.log" 2>&1 &
  echo $! >"$state/pid"
  set +m
  until curl -sf -o /dev/null "$url/static/style/base.css"; do
    kill -0 "$(cat "$state/pid")" 2>/dev/null || { cat "$state/start.log" ".tmp/$port/server.log" >&2 || true; exit 1; }
    sleep 0.2
  done

  local game=$url
  for i in $(seq "$players"); do
    local session="emojix-$port-p$i"
    echo "$session" >>"$state/sessions"
    opened+=("$session")
    cli "$session" open "$game" >/dev/null
    if [ "$i" = 1 ]; then
      cli "$session" click "getByRole('button', { name: 'New game' })" >/dev/null
      game=$(cli "$session" --raw eval "location.href" | tr -d '"')
    fi
  done
  if [ "$players" -gt 1 ]; then
    cli "emojix-$port-p1" click "getByRole('button', { name: 'Start game' })" >/dev/null
  fi
  ours "$(cat "$state/pid")" || { echo "stopped while starting" >&2; exit 1; }
  trap - EXIT INT TERM HUP

  cat <<EOF
Game:    $game
Log:     $PWD/.tmp/$port/server.log
Players: $(paste -sd' ' "$state/sessions")

The browsers run without a window. This opens one that lists the players, click one to watch:
  cd $PWD && playwright-cli show

To play, run these from the same folder (the first player tells first):
  s=emojix-$port-p1
  playwright-cli -s=\$s snapshot                              # what the player sees, with element refs
  playwright-cli -s=\$s click "form[action\$='/pick'] button >> nth=0"
  playwright-cli -s=emojix-$port-p2 fill "#guess-input" "cat" --submit
  playwright-cli -s=\$s screenshot
  playwright-cli -s=\$s resize 390 844                        # phone size
  ./play.sh stop
EOF
}

case ${1:-} in
  start) start "${@:2}" ;;
  stop) stop ;;
  *) sed -n '2,3s/^# //p' "$0" >&2; exit 2 ;;
esac
