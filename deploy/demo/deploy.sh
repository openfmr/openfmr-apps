#!/bin/sh
# Builds the demo and puts it on a server with k3s, or updates it:
#   deploy/demo/deploy.sh SSH-NAME WEB-ADDRESS [MARKETPLACE]
# such as: deploy/demo/deploy.sh my-server demo.example.org https://market.example.org
# It takes what is committed, so commit first. The first time it also makes the passwords.
set -eu
server=$1 host=$2 market=${3-}
cd "$(dirname "$0")/../.."
[ -z "$(git status --porcelain)" ] || { echo "Commit first, so that everybody can see what is online."; exit 1; }
tag=$(git rev-parse --short=12 HEAD)
engine=openfmr-demo-engine:2d9d0e2 # the same as in compose.yaml
source=https://github.com/openfmr/openfmr.git#2d9d0e22d6ffd9689ccd3ee6c2e749fc2ec21827
out=$(mktemp -d)
# One connection for all steps: servers often refuse many in a short time. The path must be short.
line=$(mktemp -d /tmp/line.XXXXXX)
remote() { ssh -o BatchMode=yes -o ControlMaster=auto -o ControlPersist=10m -o ControlPath="$line/%C" "$server" "export KUBECONFIG=\${KUBECONFIG:-\$HOME/.kube/config}; $1"; }
trap 'ssh -o ControlPath="$line/%C" -O exit "$server" 2>/dev/null || true; rm -rf "$out" "$line"' EXIT

pnpm install --frozen-lockfile && pnpm build
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$out/clinic" ./clinic
docker build -q --platform linux/amd64 --provenance=false -t "openfmr-demo-clinic:$tag" -f deploy/demo/Dockerfile "$out"
docker build -q --platform linux/amd64 --provenance=false -t "$engine" "$source"
docker save --platform linux/amd64 "openfmr-demo-clinic:$tag" "$engine" | gzip | remote 'gunzip | sudo -n k3s ctr images import -'

sed "s/@HOST@/$host/g; s/@TAG@/$tag/g; s|@MARKET@|$market|g" deploy/demo/demo.yaml >"$out/demo.yaml"
python3 deploy/demo/realm.py login/realm.json >"$out/realm.json"
remote 'kubectl create namespace openfmr-demo --dry-run=client -o yaml | kubectl apply -f -' >/dev/null
# The passwords are made on the server, stay there, and are never printed.
remote 'set -eu; umask 077; k="kubectl -n openfmr-demo"; new() { head -c 24 /dev/urandom | od -An -tx1 | tr -d " \n"; }
  $k get secret openfmr-demo-database >/dev/null 2>&1 || { a=$(new) o=$(new) p=$(new) h=127.0.0.1:5432
    printf "apiVersion: v1\nkind: Secret\nmetadata: {name: openfmr-demo-database}\nstringData:\n  admin: \"%s\"\n  admin-url: postgres://postgres:%s@$h/postgres\n  owner-url: postgres://openfmr_owner:%s@$h/openfmr\n  app-url: postgres://openfmr_app:%s@$h/openfmr\n" "$a" "$a" "$o" "$p" | $k create -f -; }
  $k get secret openfmr-demo-login >/dev/null 2>&1 ||
    printf "apiVersion: v1\nkind: Secret\nmetadata: {name: openfmr-demo-login}\nstringData:\n  clinic: \"%s\"\n  seed: \"%s\"\n  administrator: \"%s\"\n" "$(new)" "$(new)" "$(new)" | $k create -f -'
remote 'kubectl -n openfmr-demo create secret generic openfmr-demo-realm --from-file=realm.json=/dev/stdin --dry-run=client -o yaml | kubectl apply -f -' <"$out/realm.json"
tar -C deploy/demo -cf - people.json seed.sh | remote 'd=$(mktemp -d) && tar -C "$d" -xf - && kubectl -n openfmr-demo create configmap openfmr-demo-people --from-file="$d" --dry-run=client -o yaml | kubectl apply -f -; rm -rf "$d"'
remote 'kubectl apply -f -' <"$out/demo.yaml"
remote 'kubectl -n openfmr-demo rollout restart deployment/openfmr-demo && kubectl -n openfmr-demo rollout status deployment/openfmr-demo --timeout=15m'
echo "It is at https://$host as soon as the certificate and the login server are ready."
