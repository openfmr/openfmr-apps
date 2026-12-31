#!/bin/bash
# Asks for a secret of the real marketplace and stores it on the server. Run it yourself, in your own terminal:
#   deploy/shop/secrets.sh SSH-NAME esewa      the product code and the secret key from eSewa
#   deploy/shop/secrets.sh SSH-NAME mail       the mail server, and who looks after the marketplace
# What you type for a password or key isn't shown, and isn't written down on this computer.
set -euo pipefail
server=${1:?SSH-NAME} what=${2:?esewa or mail}
ask() { local v; read -rp "$2: " v; [ -n "$v" ] || { echo "This is needed." >&2; exit 1; }; printf -v "$1" %s "$v"; }
hidden() { local v; read -rsp "$2 (not shown): " v; echo; [ -n "$v" ] || { echo "This is needed." >&2; exit 1; }; printf -v "$1" %s "$v"; }
entry() { printf '  %s: %s\n' "$1" "$(printf %s "$2" | base64 | tr -d '\n')"; }
case $what in
esewa)
  ask code "Product code"
  hidden key "Secret key"
  entries=$(entry code "$code"; entry secret "$key") ;;
mail)
  ask host "Mail server, such as smtp.example.org"
  ask port "Its port, 587 or 465"
  case $port in 587) starttls=true tls=false ;; 465) starttls=false tls=true ;; *) echo "Only 587 and 465 are encrypted from here." >&2; exit 1 ;; esac
  ask user "Name to log in there"
  hidden password "Its password"
  ask from "Address that the emails come from"
  ask administrator "Email address of who looks after the marketplace"
  entries=$(entry host "$host"; entry port "$port"; entry starttls $starttls; entry tls $tls; entry user "$user"; entry password "$password"; entry from "$from"; entry administrator "$administrator") ;;
*) echo "esewa or mail" >&2; exit 1 ;;
esac
# Through the connection itself, so that nothing appears in a list of programs. "replace" keeps no copy in notes.
printf 'apiVersion: v1\nkind: Secret\nmetadata: {name: openfmr-shop-%s, namespace: openfmr-shop}\ndata:\n%s\n' "$what" "$entries" |
  ssh "$server" 'export KUBECONFIG=${KUBECONFIG:-$HOME/.kube/config}; set -e; umask 077
    kubectl create namespace openfmr-shop --dry-run=client -o yaml | kubectl apply -f - >/dev/null
    f=$(mktemp); trap "rm -f $f" EXIT; cat >"$f"
    kubectl create -f "$f" 2>/dev/null || kubectl replace -f "$f"'
echo "Run deploy/shop/deploy.sh to use it."
