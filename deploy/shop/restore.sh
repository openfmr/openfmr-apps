#!/bin/sh
# Puts a backup back, on the server where deploy.sh ran before. EVERYTHING SINCE THAT BACKUP IS LOST, so it asks first:
#   deploy/shop/restore.sh SSH-NAME FOLDER DAY       such as: deploy/shop/restore.sh my-server ~/market-backups 2030-01-31
# What was there is kept beside it on the server, as market.db.before.
set -eu
server=${1:?SSH-NAME} folder=${2:?FOLDER} day=${3:?DAY}
market=$folder/market-$day.db people=$folder/login-$day.dump
[ -s "$market" ] && [ -s "$people" ] || { echo "There is no whole backup of $day in $folder."; exit 1; }
printf 'This replaces all accounts and purchases on %s with those of %s. Type the day to go on: ' "$server" "$day"
read -r typed
[ "$typed" = "$day" ] || { echo "Nothing was changed."; exit 1; }
line=$(mktemp -d /tmp/line.XXXXXX)
remote() { ssh -o BatchMode=yes -o ControlMaster=auto -o ControlPersist=10m -o ControlPath="$line/%C" "$server" "export KUBECONFIG=\${KUBECONFIG:-\$HOME/.kube/config}; set -e; k='kubectl -n openfmr-shop'; $1"; }
trap 'ssh -o ControlPath="$line/%C" -O exit "$server" 2>/dev/null || true; rm -rf "$line"' EXIT

remote '$k scale deployment/openfmr-shop deployment/openfmr-shop-login --replicas=0
  $k wait --for=delete pod -l "app in (openfmr-shop, openfmr-shop-login)" --timeout=2m'
# One transaction: either all accounts come back, or nothing changes.
remote '$k exec -i deploy/openfmr-shop-people -- pg_restore -U login -d login --clean --if-exists --single-transaction' <"$people"
remote '$k delete pod restore --ignore-not-found >/dev/null; cat <<END | $k apply -f - >/dev/null
apiVersion: v1
kind: Pod
metadata: {name: restore, namespace: openfmr-shop}
spec:
  automountServiceAccountToken: false
  restartPolicy: Never
  securityContext: {runAsNonRoot: true, runAsUser: 65532, runAsGroup: 65532, seccompProfile: {type: RuntimeDefault}}
  containers:
  - name: restore
    image: docker.io/library/postgres:18-alpine
    command: [sleep, "600"]
    volumeMounts: [{name: data, mountPath: /data}]
    securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}
  volumes: [{name: data, persistentVolumeClaim: {claimName: data}}]
END
$k wait --for=condition=ready pod/restore --timeout=2m'
# Its two companions belong to the old file and would spoil the new one.
remote '$k exec -i restore -- sh -euc "umask 077; cat >/data/new; [ ! -e /data/market.db ] || mv /data/market.db /data/market.db.before
  for x in wal shm; do [ ! -e /data/market.db-\$x ] || mv /data/market.db-\$x /data/market.db.before-\$x; done; mv /data/new /data/market.db"; $k delete pod restore --wait=false' <"$market"
remote '$k scale deployment/openfmr-shop deployment/openfmr-shop-login --replicas=1; $k rollout status deployment/openfmr-shop-login --timeout=15m; $k rollout status deployment/openfmr-shop --timeout=5m'
echo "The marketplace is as it was on $day. Purchases since then are in the list at eSewa: write them down again by hand."
