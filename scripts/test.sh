#!/bin/sh
# Every check. The browser tests use a fresh engine and a real Chrome.
# Parts that don't need each other run at the same time. What you add goes to the browser tests:
#   scripts/test.sh --project=login --no-deps
# With something added, the marketplace's own browser tests are left out.
set -eu
# The engine gets this port and the app the next one. The login server gets the third after it, and the
# app that uses it the fourth. The marketplace gets the fifth, and the imitation of the payment service
# the sixth. The marketplace with a login server gets the seventh, that login server the eighth, and the
# page with the emails the ninth. One of the browser tests uses the second. Choose another to test two worktrees at once.
export OPENFMR_TEST_PORT="${OPENFMR_TEST_PORT:-8092}"
cd "$(dirname "$0")/.."
logs=$(mktemp -d)
export CLINIC_LOGIN_PORT=$((OPENFMR_TEST_PORT + 3))
market=http://127.0.0.1:$((OPENFMR_TEST_PORT + 5))
paygate_port=$((OPENFMR_TEST_PORT + 6))
market_login=http://127.0.0.1:$((OPENFMR_TEST_PORT + 7))
export MARKET_LOGIN_PORT=$((OPENFMR_TEST_PORT + 8)) MARKET_MAILS_PORT=$((OPENFMR_TEST_PORT + 9)) MARKET_SMTP_PORT=0 # 0 is any that is free
market_people() { MARKET_PUBLIC_URL=$market_login docker compose -f compose.market.yaml "$@"; }
login_app=http://127.0.0.1:$((OPENFMR_TEST_PORT + 4))
test_engine() { CLINIC_PUBLIC_URL=$login_app docker compose -f compose.test.yaml -f compose.login.yaml "$@"; }
pids=
cleanup() {
  # shellcheck disable=SC2086
  [ -z "$pids" ] || kill $pids 2>/dev/null || true
  [ -z "$ours" ] || { test_engine down -v; market_people down -v; } >/dev/null 2>&1 || true
  rm -rf "$logs"
}
ours=
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
if [ -n "$(test_engine ps -q)" ]; then
  echo "A test already uses port $OPENFMR_TEST_PORT. Choose another OPENFMR_TEST_PORT, or if it was cut off, run:"
  echo "  OPENFMR_TEST_PORT=$OPENFMR_TEST_PORT docker compose -f compose.test.yaml down -v --remove-orphans"
  exit 1
fi
if curl -s -o /dev/null "http://127.0.0.1:$((OPENFMR_TEST_PORT + 1))/"; then
  echo "Another program already answers on port $((OPENFMR_TEST_PORT + 1)). Stop it, or choose another OPENFMR_TEST_PORT."
  exit 1
fi
ours=yes

check() { go vet "$@" && go test -race "$@"; }
go_checks() {
  unformatted=$(gofmt -l clinic kit market)
  [ -z "$unformatted" ] || { echo "Run gofmt -w on: $unformatted"; return 1; }
  # shellcheck disable=SC2046
  check $(go list ./... | grep -vE '/(clinic|market)(/web)?$')
}
start_engine() {
  market_people up -d && test_engine up -d --wait || return 1
  tries=0
  until curl -sf "http://127.0.0.1:$OPENFMR_TEST_PORT/readyz" >/dev/null; do
    tries=$((tries + 1))
    [ $tries -lt 180 ] || { test_engine logs engine; return 1; }
    sleep 0.5
  done
  scripts/login.sh "$OPENFMR_TEST_PORT" "$CLINIC_LOGIN_PORT" || return 1
  tries=0
  until curl -sf "http://127.0.0.1:$MARKET_LOGIN_PORT/realms/market/.well-known/openid-configuration" >/dev/null; do
    tries=$((tries + 1))
    [ $tries -lt 1200 ] || { market_people logs login; return 1; }
    sleep 0.5
  done
  market_people exec -T login sh -s <deploy/shop/settings.sh
}
# The program holds the screens inside, so its own packages are checked after they are built.
screens() {
  pnpm install --frozen-lockfile && pnpm exec tsc -p clinic/e2e && pnpm exec tsc -p market/e2e && pnpm build && pnpm size &&
    check ./clinic ./clinic/web ./market ./market/web && go build -o bin/ ./clinic ./market &&
    scripts/releases.sh "$logs/releases"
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
app=http://127.0.0.1:$((OPENFMR_TEST_PORT + 1))
CLINIC_LISTEN=${app#http://} CLINIC_PUBLIC_URL=$app \
  CLINIC_FHIR_URL=http://127.0.0.1:$OPENFMR_TEST_PORT/demo/fhir \
  CLINIC_PRACTICE_TOKEN_URL=http://127.0.0.1:$OPENFMR_TEST_PORT/dev/token \
  CLINIC_MARKET_URL=$market \
  bin/clinic >"$logs/app" 2>&1 & app_pid=$! pids=$!
CLINIC_LISTEN=${login_app#http://} CLINIC_PUBLIC_URL=$login_app \
  CLINIC_FHIR_URL=http://127.0.0.1:$OPENFMR_TEST_PORT/demo/fhir \
  CLINIC_LOGIN_ISSUER=http://127.0.0.1:$CLINIC_LOGIN_PORT/realms/clinic CLINIC_LOGIN_SECRET=for-trying-out-only \
  bin/clinic >"$logs/login-app" 2>&1 & pids="$pids $!"
node market/try/paygate.mjs "$paygate_port" >"$logs/paygate" 2>&1 & pids="$pids $!"
MARKET_LISTEN=${market#http://} MARKET_PUBLIC_URL=$market MARKET_DATA=$logs/market.db MARKET_CURRENCY=NPR \
  MARKET_TEST_LOAD=0 MARKET_RELEASES=$logs/releases MARKET_ESEWA_URL=http://127.0.0.1:$paygate_port MARKET_ESEWA_CODE=EPAYTEST MARKET_ESEWA_SECRET=for-trying-out-only \
  MARKET_PAYGATE_URL=http://127.0.0.1:$paygate_port MARKET_PAYGATE_KEY=for-trying-out-only \
  bin/market >"$logs/market" 2>&1 & pids="$pids $!"
mkdir "$logs/backup"
MARKET_LISTEN=${market_login#http://} MARKET_PUBLIC_URL=$market_login MARKET_DATA=$logs/market-login.db MARKET_BACKUP=$logs/backup MARKET_TEST_LOAD=0 \
  MARKET_LOGIN_ISSUER=http://127.0.0.1:$MARKET_LOGIN_PORT/realms/market MARKET_LOGIN_SECRET=for-trying-out-only \
  MARKET_MAIL_SERVER=$(market_people port login 2525) MARKET_MAIL_FROM=market@example.org \
  bin/market >"$logs/market-login" 2>&1 & pids="$pids $!"
tries=0
until curl -sf "$app/livez" && curl -sf "$login_app/livez" && curl -sf "$market/livez" && curl -sf "$market_login/livez"; do
  tries=$((tries + 1))
  { [ $tries -lt 300 ] && kill -0 $app_pid 2>/dev/null; } || { cat "$logs/app" "$logs/market" "$logs/market-login"; exit 1; }
  sleep 0.1
done
market_tests() { [ $# -gt 0 ] || pnpm e2e:market; }
market_tests "$@" >"$logs/market-tests" 2>&1 & market_tests_pid=$!
pnpm e2e "$@" || { failed=1; echo "The app's log:"; tail -n 40 "$logs/app" "$logs/login-app"; }
finish market-tests $market_tests_pid
[ $failed = 0 ] || tail -n 40 "$logs/market" "$logs/market-login"
exit $failed
