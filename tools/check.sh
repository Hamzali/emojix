#!/usr/bin/env bash
# Everything to pass before a merge, at low priority: format, vet and race tests
# side by side, then the browser suite in three parts. Needs about 4 minutes.
# usage: tools/check.sh [go]   (go: without the browser suite; E2E_PORT: first of 3 ports)
set -uo pipefail
cd "$(dirname "$0")/.."

logs=$(mktemp -d)
export GOMAXPROCS=${GOMAXPROCS:-2} # each check gets about 2 cores
failed=0 names=() pids=()
# INT, not TERM: Playwright then stops its game servers.
trap 'kill -INT "${pids[@]}" 2>/dev/null; exit 130' INT TERM

run() {
  local name=$1; shift
  nice -n 15 "$@" >"$logs/$name" 2>&1 &
  names+=("$name") pids+=($!)
}
finish() {
  for i in "${!pids[@]}"; do
    if wait "${pids[$i]}"; then
      echo "ok      ${names[$i]} $(grep -oE '[0-9]+ (passed|flaky|skipped)' "$logs/${names[$i]}" | paste -sd' ')"
    else
      failed=1
      echo "FAILED  ${names[$i]}, full log: $logs/${names[$i]}"
      grep -E '^\s*--- FAIL|\.go:[0-9]+|^FAIL|›.*───|Error:|\.go$|panic' "$logs/${names[$i]}" | head -20
    fi
  done
  names=() pids=()
}

all=$(go list ./...) || exit 1
root=$(head -1 <<<"$all")
mapfile -t packages < <(tail -n +2 <<<"$all")
run format bash -c 'out=$(gofmt -l .) && echo "$out" && [ -z "$out" ]'
run vet go vet ./...
run root-tests go test -race -cover -count=1 "$root"
run package-tests go test -race -cover -count=1 "${packages[@]}"
finish

# Not next to the race tests: these wait for real clocks.
if [ "${1:-}" != go ]; then
  cd e2e || exit 1
  [ -d node_modules ] || npm ci --silent || exit 1
  for part in 1 2 3; do
    E2E_PORT=$((${E2E_PORT:-9104} + part - 1)) run "browser-$part" \
      node_modules/.bin/playwright test --forbid-only --reporter=line --shard="$part/3" --output="test-results/$part"
  done
  finish
fi

[ $failed = 0 ] && rm -rf "$logs"
exit $failed
