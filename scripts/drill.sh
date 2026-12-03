#!/bin/sh
set -eu

assets=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

if [ -x "$assets/coldrelease" ] && [ -x "$assets/drill-fixtures" ]; then
	cli=$assets/coldrelease
	fixtures=$assets/drill-fixtures
else
	cd "$assets/.."
	go_bin=${GO:-go}
	CGO_ENABLED=0 "$go_bin" build -trimpath -buildvcs=false -o "$work/coldrelease" ./cmd/coldrelease
	CGO_ENABLED=0 "$go_bin" build -trimpath -buildvcs=false -o "$work/drill-fixtures" ./cmd/drill-fixtures
	cli=$work/coldrelease
	fixtures=$work/drill-fixtures
fi
"$fixtures" "$work/exercise"
data=$work/exercise

expect_rejection() {
	mirror=$1
	state=$2
	reason=$3
	if "$cli" verify --repo "$data/$mirror" --state "$state" >"$work/receipt" 2>"$work/error"; then
		echo "Unexpectedly accepted $mirror" >&2
		exit 1
	fi
	if [ -s "$work/receipt" ] || ! grep -Fq "$reason" "$work/error"; then
		cat "$work/error" >&2
		echo "Expected no receipt and a rejection containing $reason" >&2
		exit 1
	fi
	printf '%s: %s\n' "$mirror" "$(cat "$work/error")"
}

"$cli" init --kit "$data/kit" --state "$work/state" >/dev/null
"$cli" preflight --state "$work/state" --repo "$data/current" >"$work/preflight"
grep -Fq '"checks_passed": true' "$work/preflight"
grep -Fq '"root_expires":' "$work/preflight"
if "$cli" preflight --state "$work/state" --repo "$data/unavailable" >"$work/preflight"; then
	echo 'Unexpectedly passed preflight with a missing mirror' >&2
	exit 1
else
	test "$?" -eq 1
fi
grep -Fq '"checks_passed": false' "$work/preflight"
echo "preflight: reported the installed root and detected an unavailable mirror"
expect_rejection tampered "$work/state" "digest mismatch"
"$cli" verify --repo "$data/current" --state "$work/state" >"$work/receipt"
grep -Fq '"sequence": 2' "$work/receipt"
for image in "$data"/current/targets/*.recovery.img; do
	digest=$(sha512sum "$image" | cut -d ' ' -f 1)
	cmp "$image" "$work/state/verified-$digest.img"
done
echo "current: accepted sequence 2 and published an exact copy"

"$cli" init --kit "$data/kit" --state "$work/fresh" >/dev/null
expect_rejection old "$work/fresh" "minimum 2"
expect_rejection expired "$work/fresh" "expired"

"$cli" verify --minimum-sequence 2 --state "$work/fresh" \
	--repo "$data/unavailable" --repo "$data/tampered" --repo "$data/current" \
	>"$work/receipt" 2>"$work/error"
grep -Fq '"sequence": 2' "$work/receipt"
grep -Fq 'unavailable' "$work/error"
grep -Fq 'Trying next repository' "$work/error"
grep -Fq 'digest mismatch' "$work/error"
echo "incident: skipped unavailable and tampered mirrors and accepted sequence 2"
