#!/bin/sh
# Builds the practice version of the marketplace and puts it on a server with k3s, or updates it:
#   deploy/market/deploy.sh SSH-NAME WEB-ADDRESS      such as: deploy/market/deploy.sh my-server market.example.org
# It takes what is committed, so commit first. The first time it also makes the passwords.
set -eu
server=$1 host=$2
cd "$(dirname "$0")/../.."
[ -z "$(git status --porcelain)" ] || { echo "Commit first, so that everybody can see what is online."; exit 1; }
tag=$(git rev-parse --short=12 HEAD)
out=$(mktemp -d)
# One connection for all steps: servers often refuse many in a short time. The path must be short.
line=$(mktemp -d /tmp/line.XXXXXX)
remote() { ssh -o BatchMode=yes -o ControlMaster=auto -o ControlPersist=10m -o ControlPath="$line/%C" "$server" "export KUBECONFIG=\${KUBECONFIG:-\$HOME/.kube/config}; $1"; }
trap 'ssh -o ControlPath="$line/%C" -O exit "$server" 2>/dev/null || true; rm -rf "$out" "$line"' EXIT

pnpm install --frozen-lockfile && pnpm build
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64
go build -trimpath -ldflags="-s -w" -o "$out/out/market" ./market
scripts/releases.sh "$out/out/releases"
cp market/try/paygate.mjs market/try/examples.mjs deploy/market/examples.sh "$out"
docker build -q --platform linux/amd64 --provenance=false -t "openfmr-market:$tag" -f deploy/market/Dockerfile "$out"
docker save --platform linux/amd64 "openfmr-market:$tag" | gzip | remote 'gunzip | sudo -n k3s ctr images import -'

remote 'kubectl create namespace openfmr-market --dry-run=client -o yaml | kubectl apply -f -' >/dev/null
# The passwords are made on the server, stay there, and are never printed.
remote 'set -eu; umask 077; k="kubectl -n openfmr-market"; new() { head -c 24 /dev/urandom | od -An -tx1 | tr -d " \n"; }
  $k get secret openfmr-market-login >/dev/null 2>&1 ||
    printf "apiVersion: v1\nkind: Secret\nmetadata: {name: openfmr-market-login}\nstringData:\n  market: \"%s\"\n  pay: \"%s\"\n  administrator: \"%s\"\n" "$(new)" "$(new)" "$(new)" | $k create -f -'
remote 'kubectl -n openfmr-market create configmap openfmr-market-realm --from-file=realm.json=/dev/stdin --dry-run=client -o yaml | kubectl apply -f -' <deploy/market/realm.json
sed "s/@HOST@/$host/g; s/@TAG@/$tag/g" deploy/market/market.yaml | remote 'kubectl apply -f -'
remote 'kubectl -n openfmr-market rollout restart deployment/openfmr-market && kubectl -n openfmr-market rollout status deployment/openfmr-market --timeout=15m'
echo "It is at https://$host as soon as the certificate and the login server are ready."
