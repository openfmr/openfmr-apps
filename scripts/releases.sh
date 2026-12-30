#!/bin/sh
# Builds clinic programs of made-up versions for trying out, in the folder that you name. Really, keep
# the program of each version that was published there instead. They all do the same here, but the
# oldest: that one stands for a version that knew no text size.
set -eu
cd "$(dirname "$0")/.."
mkdir -p "$1"
go build -o "$1/0.0.8" -ldflags "-X github.com/openfmr/openfmr-apps/kit/release.Version=0.0.8" ./clinic
cp "$1/0.0.8" "$1/0.0.9"
mv "$1/0.0.8" "$1/program"
cat >"$1/0.0.8" <<'EOF'
#!/bin/sh
setup=$(/bin/cat)
case "$setup" in *textSize*) echo '{"wrong":["textSize"]}' ;; *) echo "$setup" | "${0%/*}/program" "$@" ;; esac
EOF
chmod +x "$1/0.0.8"
