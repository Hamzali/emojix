#!/usr/bin/env bash
# Everything to pass before a merge, side by side at low priority: format, vet,
# race tests and the browser suite. Prints one line per check and the failures.
# usage: tools/check.sh [go]   (go: without the browser suite)
set -uo pipefail
cd "$(dirname "$0")/.."

logs=$(mktemp -d)
export GOMAXPROCS=${GOMAXPROCS:-2} # each check gets about 2 cores
names=() pids=()
run() {
  local name=$1; shift
  nice -n 15 "$@" >"$logs/$name" 2>&1 &
  names+=("$name") pids+=($!)
}

root=$(go list .) || exit 1
mapfile -t packages < <(go list ./... | grep -vx "$root")
run format bash -c 'out=$(gofmt -l .) && echo "$out" && [ -z "$out" ]'
run vet go vet ./...
run root-tests go test -race -cover -count=1 .
run package-tests go test -race -cover -count=1 "${packages[@]}"
if [ "${1:-}" != go ]; then
  [ -d e2e/node_modules ] || (cd e2e && npm ci --silent) || exit 1
  run browser bash -c 'cd e2e && npx playwright test --reporter=line'
fi

failed=0
for i in "${!pids[@]}"; do
  if wait "${pids[$i]}"; then
    echo "ok      ${names[$i]}"
  else
    failed=1
    echo "FAILED  ${names[$i]}, full log: $logs/${names[$i]}"
    grep -E '^\s*--- FAIL|\.go:[0-9]+|^FAIL|›.*───|Error:|\.go$|: error|panic' "$logs/${names[$i]}" | head -20
  fi
done
grep -hE '^\s+[0-9]+ (passed|failed|flaky|skipped)' "$logs/browser" 2>/dev/null
[ $failed = 0 ] && rm -rf "$logs"
exit $failed
