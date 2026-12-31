#!/bin/sh
# Starts the marketplace at http://127.0.0.1:8089, with made-up examples and imitations of the
# payment services. No money moves. Ctrl+C stops it.
#   scripts/market.sh --login    with the login server of the real marketplace, where you make an account.
#                                The emails appear at http://127.0.0.1:8085. It forgets the accounts when it stops.
# To use it from the clinic app: CLINIC_MARKET_URL=http://127.0.0.1:8089 scripts/dev.sh
set -eu
cd "$(dirname "$0")/.."
people= market= paygate=
stop() {
  kill $market $paygate 2>/dev/null || true
  [ -z "$people" ] || docker compose -f compose.market.yaml down -v
}
trap stop EXIT
trap 'exit 130' INT TERM
if [ "${1-}" = --login ]; then
  people=yes
  docker compose -f compose.market.yaml up -d
fi
pnpm install
pnpm --filter ./market/web build
mkdir -p bin
scripts/releases.sh bin/releases
go build -o bin/market ./market
node market/try/paygate.mjs 8087 & paygate=$!
export MARKET_CURRENCY="${MARKET_CURRENCY-NPR}" MARKET_TEST_LOAD=0 MARKET_RELEASES=bin/releases \
  MARKET_ESEWA_URL=http://127.0.0.1:8087 MARKET_ESEWA_CODE=EPAYTEST MARKET_ESEWA_SECRET=for-trying-out-only \
  MARKET_PAYGATE_URL=http://127.0.0.1:8087 MARKET_PAYGATE_KEY=for-trying-out-only
if [ -n "$people" ]; then
  echo "The login server starts. That takes a minute or two."
  until curl -sf http://127.0.0.1:8086/realms/market/.well-known/openid-configuration >/dev/null; do sleep 1; done
  docker compose -f compose.market.yaml exec -T login sh -s <deploy/shop/settings.sh
  echo "Emails are at http://127.0.0.1:8085. The administrator is administrator@example.org, with the password for-trying-out-only."
  # A file of its own that begins empty, because the accounts are new each time too.
  rm -f bin/market-login.db bin/market-login.db-wal bin/market-login.db-shm
  MARKET_DATA=bin/market-login.db MARKET_TRIAL=yes MARKET_LOGIN_ISSUER=http://127.0.0.1:8086/realms/market MARKET_LOGIN_SECRET=for-trying-out-only \
    MARKET_MAIL_SERVER=127.0.0.1:8084 MARKET_MAIL_FROM=market@example.org bin/market & market=$!
else
  MARKET_DATA="${MARKET_DATA-bin/market.db}" bin/market & market=$!
  until curl -sf http://127.0.0.1:8089/livez >/dev/null; do kill -0 $market; sleep 0.2; done
  node market/try/examples.mjs
fi
wait $market
