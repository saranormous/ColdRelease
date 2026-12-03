#!/bin/sh
set -eu

[ "$#" -eq 1 ] || { echo 'Usage: package-provider-starter.sh OUTPUT_DIR' >&2; exit 2; }
out=$(realpath -m -- "$1")
cd "$(dirname -- "$0")/.."
umask 022
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
name=coldrelease-provider-starter
starter=$work/$name
archive=$name.tar.gz

mkdir -p -- "$starter" "$out"
install -m 0755 -- examples/provider/stage.sh "$starter/"
install -m 0644 -- examples/provider/README.md examples/provider/check.py "$starter/"
install -m 0644 -- LICENSE "$starter/"
install -m 0644 -- scripts/check-publisher.py "$starter/demo.py"
install -m 0644 -- scripts/publisher-test-requirements.txt "$starter/requirements-demo.txt"
tar --sort=name --owner=0 --group=0 --numeric-owner --mtime='@0' -cf "$work/archive.tar" -C "$work" "$name"
gzip -n -c "$work/archive.tar" >"$work/$archive"
(cd "$work" && sha256sum "$archive") >"$work/$archive.sha256"
install -m 0644 -- "$work/$archive" "$work/$archive.sha256" "$out/"
printf 'Wrote %s/%s\n' "$out" "$archive"
