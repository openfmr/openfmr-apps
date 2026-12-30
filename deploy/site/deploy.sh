#!/bin/sh
# Puts the website on a server with k3s, or updates it: deploy/site/deploy.sh SSH-NAME WEB-ADDRESS
# It takes what is committed, so commit first. Visitors notice nothing.
set -eu
server=$1 host=$2
cd "$(dirname "$0")/../.."
[ -z "$(git status --porcelain)" ] || { echo "Commit first, so that everybody can see what is online."; exit 1; }
tag=$(git rev-parse --short=12 HEAD)
remote() { ssh -o BatchMode=yes "$server" "export KUBECONFIG=\${KUBECONFIG:-\$HOME/.kube/config}; $1"; }
docker build -q --platform linux/amd64 --provenance=false -t "openfmr-site:$tag" -f deploy/site/Dockerfile .
docker save --platform linux/amd64 "openfmr-site:$tag" | gzip | remote 'gunzip | sudo -n k3s ctr images import -'
sed "s/@HOST@/$host/g; s/@TAG@/$tag/g" deploy/site/site.yaml | remote 'kubectl apply -f -'
remote 'kubectl -n openfmr-site rollout status deployment/openfmr-site --timeout=3m'
echo "It is at https://$host as soon as the certificate is ready."
