#!/bin/sh
# Starts the marketplace at http://127.0.0.1:8089, with made-up examples and imitations of the
# payment services. No money moves. Ctrl+C stops it.
# To use it from the clinic app: CLINIC_MARKET_URL=http://127.0.0.1:8089 scripts/dev.sh
set -eu
cd "$(dirname "$0")/.."
pnpm install
pnpm --filter ./market/web build
mkdir -p bin
scripts/releases.sh bin/releases
go build -o bin/market ./market
market= paygate=
stop() { kill $market $paygate 2>/dev/null || true; }
trap stop EXIT
trap 'exit 130' INT TERM
node market/try/paygate.mjs 8087 & paygate=$!
MARKET_DATA="${MARKET_DATA-bin/market.db}" MARKET_CURRENCY="${MARKET_CURRENCY-NPR}" \
  MARKET_TEST_LOAD=0 MARKET_RELEASES=bin/releases MARKET_ESEWA_URL=http://127.0.0.1:8087 MARKET_ESEWA_CODE=EPAYTEST MARKET_ESEWA_SECRET=for-trying-out-only \
  MARKET_PAYGATE_URL=http://127.0.0.1:8087 MARKET_PAYGATE_KEY=for-trying-out-only bin/market & market=$!
until curl -sf http://127.0.0.1:8089/livez >/dev/null; do kill -0 $market; sleep 0.2; done
node market/try/examples.mjs
wait $market
