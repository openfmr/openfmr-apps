#!/bin/sh
# Puts the website on a server with k3s, or updates it: deploy/site/deploy.sh SSH-NAME WEB-ADDRESS
# It takes what is committed, so commit first. Visitors notice nothing.
set -eu
server=$1 host=$2
cd "$(dirname "$0")/../.."
[ -z "$(git status --porcelain)" ] || { echo "Commit first, so that everybody can see what is online."; exit 1; }
tag=$(git rev-parse --short=12 HEAD)
# One connection for all steps: servers often refuse many in a short time. The path must be short.
line=$(mktemp -d /tmp/line.XXXXXX)
remote() { ssh -o BatchMode=yes -o ControlMaster=auto -o ControlPersist=10m -o ControlPath="$line/%C" "$server" "export KUBECONFIG=\${KUBECONFIG:-\$HOME/.kube/config}; $1"; }
trap 'ssh -o ControlPath="$line/%C" -O exit "$server" 2>/dev/null || true; rm -rf "$line"' EXIT
docker build -q --platform linux/amd64 --provenance=false -t "openfmr-site:$tag" -f deploy/site/Dockerfile .
docker save --platform linux/amd64 "openfmr-site:$tag" | gzip | remote 'gunzip | sudo -n k3s ctr images import -'
sed "s/@HOST@/$host/g; s/@TAG@/$tag/g" deploy/site/site.yaml | remote 'kubectl apply -f -'
remote 'kubectl -n openfmr-site rollout status deployment/openfmr-site --timeout=3m'
echo "It is at https://$host as soon as the certificate is ready."
