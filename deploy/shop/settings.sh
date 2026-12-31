#!/bin/sh
# Runs inside the login server's container. It brings the settings that may change to a login server that
# has accounts already, and the mail server also to a new one: a password in realm.json could spoil that file.
# It sets the mail server, the secret of the marketplace, and its address.
set -eu
export HOME=/tmp KC_CLI_CLIENT_SECRET="$KC_BOOTSTRAP_ADMIN_CLIENT_SECRET"
k() { /opt/keycloak/bin/kcadm.sh "$@" --config /tmp/settings; }
trap 'rm -f /tmp/settings' EXIT
k config credentials --server "http://127.0.0.1:$KC_HTTP_PORT${KC_HTTP_RELATIVE_PATH:-}" --realm master --client "$KC_BOOTSTRAP_ADMIN_CLIENT_ID" >/dev/null 2>&1
text() { printf '"%s"' "$(printf %s "$1" | sed 's/\\/\\\\/g; s/"/\\"/g')"; } # as JSON
printf '{"smtpServer":{"host":%s,"port":%s,"from":%s,"fromDisplayName":"OpenFMR Marketplace","auth":%s,"user":%s,"password":%s,"starttls":%s,"ssl":%s}}' \
  "$(text "$MAIL_HOST")" "$(text "$MAIL_PORT")" "$(text "$MAIL_FROM")" "$(text "$MAIL_LOGIN")" "$(text "$MAIL_USER")" "$(text "$MAIL_PASSWORD")" "$(text "$MAIL_STARTTLS")" "$(text "$MAIL_TLS")" |
  k update realms/market -f -
id=$(k get clients -r market -q clientId=openfmr-market --fields id --format csv --noquotes)
printf '{"secret":%s,"redirectUris":[%s],"attributes":{"post.logout.redirect.uris":%s}}' \
  "$(text "$MARKET_SECRET")" "$(text "$MARKET_ADDRESS/api/login/callback")" "$(text "$MARKET_ADDRESS/")" |
  k update "clients/$id" -r market --merge -f -
echo "The login server has the settings."
