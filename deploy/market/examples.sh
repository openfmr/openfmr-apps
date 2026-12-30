#!/bin/sh
# Fills the empty marketplace before anybody can reach it. It runs inside the pod with the practice login,
# so what is offered at first belongs to people as whom nobody can log in from outside.
set -eu
rm -rf /data/*
MARKET_TEST_LOAD=0 MARKET_LISTEN=127.0.0.1:8089 MARKET_PUBLIC_URL=http://127.0.0.1:8089 /market &
market=$!
until wget -qO /dev/null http://127.0.0.1:8089/livez 2>/dev/null; do kill -0 $market; sleep 1; done
node /try/examples.mjs
kill $market
wait $market || true
