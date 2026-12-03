#!/bin/sh
set -eu

[ "$#" -eq 2 ] || { echo 'Usage: package.sh amd64|arm64 OUTPUT_DIR' >&2; exit 2; }
case "$1" in
	amd64|arm64) arch=$1 ;;
	*) echo 'Choose Linux amd64 or arm64' >&2; exit 2 ;;
esac
out=$(realpath -m -- "$2")
cd "$(dirname -- "$0")/.."
go_bin=${GO:-go}
umask 022
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
name=coldrelease-linux-$arch
version=${RELEASE_VERSION:-}
if [ -n "$version" ]; then
	case "$version" in
		*[!abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-]*)
			echo 'RELEASE_VERSION contains invalid characters' >&2
			exit 2
			;;
	esac
	if ! printf '%s\n' "$version" | LC_ALL=C grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.-]+)?$'; then
		echo 'RELEASE_VERSION must be a tag such as v0.1.0 or v0.1.0-rc.1' >&2
		exit 2
	fi
	name=coldrelease-$version-linux-$arch
fi
package=$stage/$name
mkdir -p -- "$package/fleet/templates" "$out"

for command in coldrelease coldrelease-inventory drill-fixtures; do
	linker_flags='-s -w'
	if [ "$command" = coldrelease ] && [ -n "$version" ]; then
		linker_flags="$linker_flags -X main.version=$version"
	fi
	GOOS=linux GOARCH="$arch" GOAMD64=v1 GOARM64=v8.0 CGO_ENABLED=0 "$go_bin" build \
		-trimpath -buildvcs=false -ldflags="$linker_flags" -o "$package/$command" "./cmd/$command"
done
install -m 0755 -- scripts/drill.sh "$package/try-demo.sh"
install -m 0755 -- fleet/setup-node.sh fleet/verify-node.sh "$package/fleet/"
install -m 0644 -- fleet/*.yml "$package/fleet/"
install -m 0644 -- fleet/templates/verify.j2 "$package/fleet/templates/"
install -m 0644 -- LICENSE SECURITY.md "$package/"
mkdir -p -- "$package/docs" "$package/examples/inventory" "$package/examples/provider"
for document in start-here recovery fleet publisher inventory codex-playbook; do
	install -m 0644 -- "docs/$document.md" "$package/docs/"
done
install -m 0644 -- examples/inventory/*.json "$package/examples/inventory/"
install -m 0755 -- examples/provider/stage.sh "$package/examples/provider/"
install -m 0644 -- examples/provider/README.md examples/provider/check.py "$package/examples/provider/"
install -m 0644 -- scripts/check-publisher.py "$package/examples/provider/demo.py"
install -m 0644 -- scripts/publisher-test-requirements.txt "$package/examples/provider/requirements-demo.txt"
cat >"$package/START-HERE.md" <<'GUIDE'
# Start with the ColdRelease drill

Run `./try-demo.sh` on Linux. It sets up a test kit, checks a good sample
image, rejects a few bad ones, and tries a backup mirror.

For a real image, use a trust kit your team authenticated ahead of time.
[Operator guide](docs/start-here.md) · [Fleet setup](docs/fleet.md)
GUIDE

# A stable tar order, timestamps, and ownership make packaging independent
# of the builder's temporary path, clock, and user ID.
archive=$name.tar.gz
# Write the tar separately so an error cannot be hidden by the gzip exit code.
tar --sort=name --owner=0 --group=0 --numeric-owner --mtime='@0' \
	-cf "$stage/package.tar" -C "$stage" "$name"
gzip -n -c "$stage/package.tar" >"$stage/$archive"
(cd "$stage" && sha256sum "$archive") >"$stage/$archive.sha256"
install -m 0644 -- "$stage/$archive" "$stage/$archive.sha256" "$out/"
printf 'Wrote %s/%s\n' "$out" "$archive"
