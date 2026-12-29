#!/bin/sh
# Every check. The browser tests use a fresh engine and a real Chrome.
# Parts that don't need each other run at the same time.
set -eu
# The engine gets this port and the app the next one. Choose another to test two worktrees at once.
export OPENFMR_TEST_PORT="${OPENFMR_TEST_PORT:-8092}"
cd "$(dirname "$0")/.."
logs=$(mktemp -d)
test_engine() { docker compose -f compose.test.yaml "$@"; }
trap 'test_engine down -v >/dev/null 2>&1; rm -r "$logs"' EXIT

check() { go vet "$@" && go test -race "$@"; }
go_checks() {
  unformatted=$(gofmt -l clinic kit)
  [ -z "$unformatted" ] || { echo "Run gofmt -w on: $unformatted"; return 1; }
  # shellcheck disable=SC2046
  check $(go list ./... | grep -vE '/clinic(/web)?$')
}
start_engine() {
  test_engine down -v && test_engine up -d --wait || return 1
  tries=0
  until curl -sf "http://127.0.0.1:$OPENFMR_TEST_PORT/readyz" >/dev/null; do
    tries=$((tries + 1))
    [ $tries -lt 180 ] || { test_engine logs engine; return 1; }
    sleep 0.5
  done
}
# The program holds the screens inside, so its own packages are checked after they are built.
screens() {
  pnpm install --frozen-lockfile && pnpm exec tsc -p clinic/e2e && pnpm build && pnpm size &&
    check ./clinic ./clinic/web && go build -o bin/clinic ./clinic
}

go_checks >"$logs/go" 2>&1 & go_pid=$!
start_engine >"$logs/engine" 2>&1 & engine_pid=$!
screens >"$logs/screens" 2>&1 & screens_pid=$!

failed=0
finish() { # name, process
  if wait "$2"; then echo "ok      $1"; else echo "FAILED  $1"; cat "$logs/$1"; failed=1; fi
}
finish go $go_pid
finish engine $engine_pid
finish screens $screens_pid
[ $failed = 0 ] || exit 1
pnpm e2e
