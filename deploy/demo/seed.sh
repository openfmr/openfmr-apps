#!/bin/sh
# Fills the empty demo with made-up people, one day of appointments and the clinic's hours.
# It runs inside the pod, once after each start.
set -eu
login=http://127.0.0.1:8081/auth/realms/clinic engine=http://127.0.0.1:8090/demo/fhir
until wget -qO /dev/null "$login/.well-known/openid-configuration" 2>/dev/null; do sleep 2; done
until wget -qO /dev/null http://127.0.0.1:8090/readyz 2>/dev/null; do sleep 2; done
token() {
  wget -qO- --post-data "grant_type=client_credentials&client_id=demo-seed&client_secret=$SEED_SECRET" \
    "$login/protocol/openid-connect/token" | sed 's/.*"access_token":"\([^"]*\)".*/\1/'
}
day=$(TZ=NPT-5:45 date +%F) # the day in Asia/Kathmandu, the time zone of the made-up clinic
sed "s/@DAY@/$day/g; s#@ISSUER@#$ISSUER#g" /demo/people.json > /tmp/people.json
# The engine asks the login server for its keys at the public address, which can take a moment.
tries=0
until wget -qO /dev/null --header "Authorization: Bearer $(token)" --header 'Content-Type: application/fhir+json' \
  --post-file /tmp/people.json "$engine"; do
  tries=$((tries + 1))
  [ $tries -lt 60 ] || { echo "The made-up people could not be saved."; exit 1; }
  sleep 5
done
echo "The demo is ready."
exec sleep infinity
