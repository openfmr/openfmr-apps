#!/bin/sh
# Builds the real marketplace and puts it on a server with k3s, or updates it:
#   deploy/shop/deploy.sh SSH-NAME WEB-ADDRESS CURRENCY     such as: deploy/shop/deploy.sh my-server shop.example.org NPR
# It takes what is committed. Store the secrets first, with secrets.sh. Accounts, purchases and backups stay.
set -eu
server=${1:?SSH-NAME} host=${2:?WEB-ADDRESS} currency=${3:?CURRENCY}
cd "$(dirname "$0")/../.."
[ -z "$(git status --porcelain)" ] || { echo "Commit first, so that everybody can see what is online."; exit 1; }
tag=$(git rev-parse --short=12 HEAD)
out=$(mktemp -d)
# One connection for all steps: servers often refuse many in a short time. The path must be short.
line=$(mktemp -d /tmp/line.XXXXXX)
remote() { ssh -o BatchMode=yes -o ControlMaster=auto -o ControlPersist=10m -o ControlPath="$line/%C" "$server" "export KUBECONFIG=\${KUBECONFIG:-\$HOME/.kube/config}; $1"; }
trap 'ssh -o ControlPath="$line/%C" -O exit "$server" 2>/dev/null || true; rm -rf "$out" "$line"' EXIT

# Only whether they hold something, never what.
for s in esewa/secret mail/password; do
  [ "$(remote "kubectl -n openfmr-shop get secret openfmr-shop-${s%/*} -o go-template='{{if .data.${s#*/}}}yes{{end}}'" 2>/dev/null)" = yes ] || { echo "First run: deploy/shop/secrets.sh $server ${s%/*}"; exit 1; }
done

pnpm install --frozen-lockfile && pnpm build
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64
mkdir -p "$out/out/releases"
go build -trimpath -ldflags="-s -w" -o "$out/out/market" ./market
# The clinic programs of earlier published versions, for the tests, if there are any: SHOP_RELEASES=FOLDER
[ -z "${SHOP_RELEASES:-}" ] || cp "$SHOP_RELEASES"/* "$out/out/releases"
docker build -q --platform linux/amd64 --provenance=false -t "openfmr-shop:$tag" -f deploy/shop/Dockerfile "$out"
docker save --platform linux/amd64 "openfmr-shop:$tag" | gzip | remote 'gunzip | sudo -n k3s ctr images import -'

# These are made on the server, stay there, and are never printed.
remote 'set -eu; umask 077; k="kubectl -n openfmr-shop"; new() { head -c 24 /dev/urandom | od -An -tx1 | tr -d " \n"; }
  $k get secret openfmr-shop-login >/dev/null 2>&1 ||
    printf "apiVersion: v1\nkind: Secret\nmetadata: {name: openfmr-shop-login}\nstringData:\n  market: \"%s\"\n  people: \"%s\"\n  settings: \"%s\"\n  administrator: \"%s\"\n" "$(new)" "$(new)" "$(new)" "$(new)" | $k create -f -'
remote 'kubectl -n openfmr-shop create configmap openfmr-shop-realm --from-file=realm.json=/dev/stdin --dry-run=client -o yaml | kubectl apply -f -' <deploy/shop/realm.json
# A copy of what is there now, before anything changes.
remote 'k="kubectl -n openfmr-shop"; $k get cronjob openfmr-shop-backup >/dev/null 2>&1 || exit 0
  $k delete job before-update --ignore-not-found >/dev/null; $k create job before-update --from=cronjob/openfmr-shop-backup && $k wait --for=condition=complete --timeout=3m job/before-update'
sed "s/@HOST@/$host/g; s/@TAG@/$tag/g; s/@CURRENCY@/$currency/g" deploy/shop/shop.yaml | remote 'kubectl apply -f -'
# Again, because a changed secret alone starts nothing.
remote 'set -e; k="kubectl -n openfmr-shop"; $k rollout status deployment/openfmr-shop-people --timeout=5m
  $k rollout restart deployment/openfmr-shop-login deployment/openfmr-shop; $k rollout status deployment/openfmr-shop-login --timeout=15m; $k rollout status deployment/openfmr-shop --timeout=5m'
remote 'kubectl -n openfmr-shop exec -i deploy/openfmr-shop-login -- sh -s' <deploy/shop/settings.sh
echo "It is at https://$host as soon as the certificate is ready."
