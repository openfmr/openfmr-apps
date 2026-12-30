#!/bin/sh
# Waits for the login server of compose.login.yaml, and tells a development engine to trust it.
# scripts/dev.sh and scripts/test.sh call it:  scripts/login.sh ENGINE_PORT LOGIN_PORT
set -eu
engine=http://127.0.0.1:$1 issuer=http://127.0.0.1:$2/realms/clinic
tries=0
until curl -sf "$issuer/.well-known/openid-configuration" >/dev/null; do
  tries=$((tries + 1))
  [ $tries -lt 600 ] || { echo "The login server did not start."; exit 1; }
  sleep 0.5
done
token=$(curl -sf -X POST "$engine/dev/token" -d scope=openfmr.manage | sed 's/.*"access_token":"\([^"]*\)".*/\1/')
# "all": what somebody may do follows from their role. A list of patients for each person comes later.
curl -sf "$engine/admin/v1/tenants/demo/issuers" -H @- -d '{"issuer":"'"$issuer"'","audience":"openfmr","users":"all"}' <<END
Authorization: Bearer $token
END
