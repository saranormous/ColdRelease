#!/bin/sh
# Stage the exact image and unsigned manifest for the provider's TUF publisher.
set -eu

if [ "$#" -ne 4 ]; then
	echo 'Usage: stage.sh PROJECT SEQUENCE IMAGE NEW_TARGETS_DIR' >&2
	exit 2
fi
project=$1
sequence=$2
source=$3
output=$4
verifier=${COLDRELEASE:-coldrelease}

if [ -e "$output" ] || [ -L "$output" ]; then
	echo "Choose a new staging directory: $output" >&2
	exit 1
fi
name=$(basename -- "$source")
if [ ! -f "$source" ] || [ "$name" = coldrelease.json ]; then
	echo 'Choose a finished image file with an image filename' >&2
	exit 1
fi
work=$(mktemp -d "$(dirname -- "$output")/.coldrelease-staging-XXXXXX")
trap 'rm -rf -- "$work"' EXIT
install -m 0644 -- "$source" "$work/$name"
"$verifier" manifest --project "$project" --sequence "$sequence" \
	--image "$work/$name" >"$work/coldrelease.json"

# Keep a staging path chosen by a concurrent job intact.
mv -nT -- "$work" "$output"
if [ -d "$work" ]; then
	echo "Staging path appeared during preparation: $output" >&2
	exit 1
fi
printf 'Staged image and unsigned manifest in %s\n' "$output"
