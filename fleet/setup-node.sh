#!/bin/sh
# Run from a trusted device or through your existing Linux machine manager.
set -eu

usage() {
	printf '%s\n' 'Usage: setup-node.sh [--enroll] DIRECTORY VERIFIER KIT REPOSITORY [REPOSITORY ...]' >&2
	exit 2
}

fail() {
	printf '%s\n' "ColdRelease setup: $*" >&2
	exit 1
}

enroll=false
if [ "${1:-}" = "--enroll" ]; then
	enroll=true
	shift
fi
[ "$#" -ge 4 ] || usage
directory=$1
verifier=$2
kit=$3
shift 3

case "$directory" in
	/*) ;;
	*) fail "use an absolute deployment directory on trusted storage" ;;
esac
[ -f "$verifier" ] && [ -x "$verifier" ] || fail "select the authenticated verifier for this machine"
for repo in "$@"; do
	case "$repo" in
		*'
'*) fail "repository paths must fit on one line" ;;
		/*) ;;
		*) fail "repository paths must be absolute" ;;
	esac
done

umask 077
if [ ! -e "$directory" ] && [ ! -L "$directory" ]; then
	"$enroll" || fail "select this new machine for enrollment with --enroll"
	mkdir -- "$directory"
fi
[ ! -L "$directory" ] && [ -d "$directory" ] &&
	[ "$(stat -c '%u:%a' -- "$directory")" = "$(id -u):700" ] ||
	fail "deployment directory must be private and owned by the account running setup"

# Serialize local setup attempts. The verifier separately locks its state.
exec 9<"$directory"
flock -x 9
state=$directory/state
marker=$directory/enrolled
if [ ! -e "$state" ] && [ ! -L "$state" ]; then
	if [ -e "$marker" ] || [ -L "$marker" ]; then
		fail "enrolled machine has missing state; recover using an authenticated current kit"
	fi
	"$enroll" || fail "select this new machine for enrollment with --enroll"
fi

assets=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
work=$(mktemp -d "$directory/.setup-XXXXXX")
trap 'rm -rf -- "$work"' EXIT
install -m 0700 -- "$verifier" "$work/coldrelease"
install -m 0700 -- "$assets/verify-node.sh" "$work/verify"
printf '%s\n' "$@" >"$work/repositories"

if [ ! -e "$state" ] && [ ! -L "$state" ]; then
	"$work/coldrelease" init --kit "$kit" --state "$state" >/dev/null
fi
"$work/coldrelease" status --state "$state" >/dev/null
printf '%s\n' 'ColdRelease state has been provisioned on this machine.' >"$work/enrolled"
mv -fT -- "$work/enrolled" "$marker"

# Replace installed files atomically. The repository list is published before
# the wrapper so a new machine can run verification as soon as it appears.
mv -fT -- "$work/coldrelease" "$directory/coldrelease"
mv -fT -- "$work/repositories" "$directory/repositories"
mv -fT -- "$work/verify" "$directory/verify"
printf 'ColdRelease ready at %s/verify\n' "$directory"
