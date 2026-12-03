#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
if [ "$#" -ne 1 ]; then
	echo "Usage: scripts/inventory-demo.sh NEW_OUTPUT_DIR" >&2
	exit 2
fi
output=$(realpath -m -- "$1")
mkdir -- "$output"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
go_bin=${GO:-go}

CGO_ENABLED=0 "$go_bin" build -trimpath -buildvcs=false -o "$work/coldrelease" ./cmd/coldrelease
CGO_ENABLED=0 "$go_bin" build -trimpath -buildvcs=false -o "$work/coldrelease-inventory" ./cmd/coldrelease-inventory
"$go_bin" run -buildvcs=false ./cmd/drill-fixtures "$work/exercise"
"$work/coldrelease" init --kit "$work/exercise/kit" --state "$work/state" >/dev/null
"$work/coldrelease" verify --repo "$work/exercise/current" --state "$work/state" >"$work/receipt.json"
ran_at=$(date -u +'%Y-%m-%dT%H:%M:%SZ')
cp examples/inventory/gateway.cdx.json examples/inventory/tls.json examples/inventory/ssh.json "$work/"
awk -v ran_at="$ran_at" '
    {print}
    /"id": "example-recovery",/ {
        printf "      \"drill\": {\"receipt\": \"receipt.json\", \"ran_at\": \"%s\", \"notes\": \"Disposable demo image\"},\n", ran_at
    }
' examples/inventory/inventory.json >"$work/inventory.json"
"$work/coldrelease-inventory" --config "$work/inventory.json" >"$output/inventory.json"
"$work/coldrelease-inventory" --config "$work/inventory.json" --format workbook-csv >"$output/pqcc-inventory.csv"
grep -Fq '"sequence": 2' "$output/inventory.json"
grep -Fq 'X25519MLKEM768' "$output/inventory.json"
grep -Fq 'SSH certificate CA' "$output/inventory.json"
grep -Fq 'Release certificate' "$output/inventory.json"
grep -Fq 'ColdRelease drill receipt recorded' "$output/pqcc-inventory.csv"
mkdir -- "$output/evidence"
cp "$work/"*.json "$output/evidence/"
printf 'Wrote %s and %s\n' "$output/inventory.json" "$output/pqcc-inventory.csv"
