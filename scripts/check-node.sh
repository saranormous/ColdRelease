#!/bin/sh
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
[ "$#" -eq 2 ] || exit 2
verifier=$1
fixtures=$2
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

"$fixtures" "$work/demo"
for host in 'first machine' 'second machine'; do
	directory=$work/$host
	"$root/fleet/setup-node.sh" --enroll "$directory" "$verifier" "$work/demo/kit" \
		"$work/unavailable" "$work/demo/tampered" "$work/demo/current"
	"$directory/verify" --minimum-sequence 2 >"$work/receipt" 2>"$work/mirror-errors"
	grep -Fq '"sequence": 2' "$work/receipt"
	grep -Fq 'Trying next repository' "$work/mirror-errors"
	cp -- "$directory/state/state.json" "$work/checkpoint"
	"$root/fleet/setup-node.sh" "$directory" "$verifier" "$work/demo/kit" "$work/demo/current"
	cmp "$work/checkpoint" "$directory/state/state.json"
done

directory=$work/first\ machine
mv -- "$directory/state" "$work/removed-state"
if "$root/fleet/setup-node.sh" --enroll "$directory" "$verifier" "$work/demo/kit" "$work/demo/current" >"$work/out" 2>"$work/error"; then
	echo 'Lost state was unexpectedly reinitialized' >&2
	exit 1
fi
grep -Fq 'enrolled machine has missing state' "$work/error"
test ! -e "$directory/state"
test -f "$work/second machine/state/state.json"
echo 'Two Linux node profiles passed: local setup, mirror fallback, rerun, and lost-state refusal.'
