#!/bin/sh
set -eu

directory=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
case "$#" in
	0) ;;
	2) [ "$1" = "--minimum-sequence" ] || exit 2 ;;
	*) echo 'Usage: verify [--minimum-sequence N]' >&2; exit 2 ;;
esac

set -- "$directory/coldrelease" verify --state "$directory/state" "$@"
while IFS= read -r repository; do
	[ -n "$repository" ] || continue
	set -- "$@" --repo "$repository"
done <"$directory/repositories"
exec "$@"
