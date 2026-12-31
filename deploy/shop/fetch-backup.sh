#!/bin/sh
# Copies the backups of the real marketplace to this computer. Run it every day, from another computer than
# the server:   deploy/shop/fetch-backup.sh SSH-NAME FOLDER
# They hold email addresses and purchases, so keep the folder on an encrypted disk.
set -eu
server=${1:?SSH-NAME} folder=${2:?FOLDER}
umask 077
mkdir -p "$folder"
new=$(mktemp -d "$folder/.new.XXXXXX")
trap 'rm -rf "$new"' EXIT
ssh -o BatchMode=yes "$server" 'export KUBECONFIG=${KUBECONFIG:-$HOME/.kube/config}; kubectl -n openfmr-shop exec deploy/openfmr-shop-people -- sh -c "cd /backup && tar -cf - market-*.db login-*.dump"' | tar -xf - -C "$new"
for part in market login; do
  latest=$(ls "$new" | grep "^$part-" | sort | tail -n 1)
  [ -n "$latest" ] && [ -s "$new/$latest" ] || { echo "There is no backup of: $part"; exit 1; }
  day=$(echo "$latest" | sed 's/^[a-z]*-//; s/\..*//')
  # Yesterday's is fine, because today's may still come.
  [ "$day" = "$(date -u +%F)" ] || [ "$day" = "$(date -u -v-1d +%F 2>/dev/null || date -u -d yesterday +%F)" ] || { echo "The latest backup of $part is old: $day"; exit 1; }
done
mv -f "$new"/* "$folder"/
echo "The backups are in $folder, up to $day."
