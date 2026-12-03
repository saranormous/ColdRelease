"""Test ColdRelease with python-tuf and disposable signing keys."""

import argparse
import json
import os
from datetime import datetime, timedelta, timezone
from pathlib import Path
from shutil import copyfile, copytree, rmtree
from subprocess import DEVNULL, run
import sys
from tempfile import TemporaryDirectory

from securesystemslib.signer import CryptoSigner
from tuf.api.metadata import MetaFile, Metadata, Role, Root, Snapshot, TargetFile, Targets, Timestamp
from tuf.api.serialization.json import JSONSerializer

PROJECT = "publisher-check"
IMAGE = "recovery.img"
MANIFEST = "coldrelease.json"
ROLE_COUNTS = {"root": (3, 2), "targets": (3, 2), "snapshot": (1, 1), "timestamp": (1, 1)}


def make_signers():
    return {
        role: [CryptoSigner.generate_mldsa(scheme="ml-dsa-65/1") for _ in range(count)]
        for role, (count, _) in ROLE_COUNTS.items()
    }


def sign(metadata, signers):
    for signer in signers:
        metadata.sign(signer, append=True)
    return metadata.to_bytes(JSONSerializer(compact=True, validate=True))


def make_root(signers, version, expires, previous_root_signers=()):
    root = Root(version=version, expires=expires, consistent_snapshot=True)
    for role, (_, threshold) in ROLE_COUNTS.items():
        root.roles[role] = Role([], threshold)
        for signer in signers[role]:
            root.add_key(signer.public_key, role)
    return sign(Metadata(root), [*previous_root_signers, *signers["root"][:2]])


def write_kit(kit, root, target):
    kit.mkdir(parents=True)
    (kit / "root.json").write_bytes(root)
    (kit / "policy.json").write_text(json.dumps({
        "version": 1, "project": PROJECT, "target": target, "minimum_sequence": 2,
    }), encoding="utf-8")


def stage_image(verifier, starter, source, sequence, approved):
    run(
        [starter / "stage.sh", PROJECT, str(sequence), source, approved],
        env={**os.environ, "COLDRELEASE": str(verifier)},
        stdout=DEVNULL, check=True,
    )


def write_mirror(mirror, roots, roles, sequence, expires, image, manifest):
    metadata_dir = mirror / "metadata"
    target_dir = mirror / "targets"
    metadata_dir.mkdir(parents=True)
    target_dir.mkdir()
    targets = {}
    for path in (image, manifest):
        target = TargetFile.from_file(path.name, path, ["sha512"])
        targets[path.name] = target
        copyfile(path, target_dir / f"{target.hashes['sha512']}.{path.name}")

    targets_bytes = sign(
        Metadata(Targets(version=sequence, expires=expires, targets=targets)),
        roles["targets"][:2],
    )
    targets_meta = MetaFile.from_data(sequence, targets_bytes, ["sha256"])
    snapshot_bytes = sign(
        Metadata(Snapshot(version=sequence, expires=expires, meta={"targets.json": targets_meta})),
        roles["snapshot"],
    )
    snapshot_meta = MetaFile.from_data(sequence, snapshot_bytes, ["sha256"])
    timestamp_bytes = sign(
        Metadata(Timestamp(version=sequence, expires=expires, snapshot_meta=snapshot_meta)),
        roles["timestamp"],
    )

    for version, root in roots.items():
        (metadata_dir / f"{version}.root.json").write_bytes(root)
    (metadata_dir / f"{sequence}.targets.json").write_bytes(targets_bytes)
    (metadata_dir / f"{sequence}.snapshot.json").write_bytes(snapshot_bytes)
    (metadata_dir / "timestamp.json").write_bytes(timestamp_bytes)


def write_fixture(verifier, starter, mirror, roots, roles, sequence, expires, image, manifest_image=None):
    with TemporaryDirectory() as directory:
        raw = Path(directory) / IMAGE
        approved = raw.parent / "approved"
        raw.write_bytes(image if manifest_image is None else manifest_image)
        stage_image(verifier, starter, raw, sequence, approved)
        staged_image = approved / IMAGE
        manifest = approved / MANIFEST
        if manifest_image is not None:
            staged_image.write_bytes(image)
        write_mirror(mirror, roots, roles, sequence, expires, staged_image, manifest)
        return manifest.read_bytes()


def call(verifier, *args, reject=None):
    result = run([verifier, *args], text=True, capture_output=True, check=False)
    if reject is not None:
        if result.returncode != 1 or result.stdout or reject not in result.stderr:
            raise RuntimeError(f"expected rejection containing {reject!r}: {result}")
        return None
    if result.returncode != 0:
        raise RuntimeError(result.stderr.strip())
    return json.loads(result.stdout)


def assert_image(receipt, sequence, root_version, expected):
    if (receipt["sequence"], receipt["root_version"]) != (sequence, root_version):
        raise RuntimeError(f"unexpected release or root version: {receipt}")
    if Path(receipt["path"]).read_bytes() != expected:
        raise RuntimeError("the staged image differs from the publisher's input")


def check_publisher(verifier, starter, work):
    now = datetime.now(timezone.utc).replace(microsecond=0)
    root_expires = now + timedelta(days=30)
    release_expires = now + timedelta(hours=2)

    first_roles = make_signers()
    first_root = make_root(first_roles, 1, root_expires)
    fixtures = work / "fixtures"
    kit = fixtures / "kit"
    write_kit(kit, first_root, IMAGE)
    state = work / "state"
    call(verifier, "init", "--kit", kit, "--state", state)

    def verify(mirror, reject=None):
        return call(verifier, "verify", "--state", state, "--repo", mirror, reject=reject)

    old, current = fixtures / "old", fixtures / "current"
    current_image = b"Independent Python TUF publisher test image.\n"
    old_manifest = write_fixture(
        verifier, starter, old, {1: first_root}, first_roles, 1, release_expires, b"Older fixture.\n",
    )
    current_manifest = write_fixture(
        verifier, starter, current, {1: first_root}, first_roles, 2, release_expires, current_image,
    )
    verify(old, reject="minimum 2")

    approved = fixtures / "approved.json"
    gate = [
        sys.executable, starter / "check.py", "--verifier", verifier,
        "--kit", kit, "--repo", current,
    ]
    approved.write_bytes(current_manifest)
    result = run([*gate, "--approved", approved], capture_output=True, text=True, check=True)
    evidence = json.loads(result.stdout)
    if evidence["sequence"] != 2 or evidence["sha512"] != json.loads(current_manifest)["sha512"] or "path" in evidence:
        raise RuntimeError(f"unexpected staging check evidence: {evidence}")
    old_approved = work / "old-approved.json"
    old_approved.write_bytes(old_manifest)
    result = run([*gate, "--approved", old_approved], capture_output=True, text=True, check=False)
    if result.returncode != 1 or result.stdout or "differs from the provider's approved build" not in result.stderr:
        raise RuntimeError(f"gate accepted the wrong approved sequence: {result}")

    tampered = fixtures / "tampered"
    copytree(current, tampered)
    image_path = next((tampered / "targets").glob(f"*.{IMAGE}"))
    image_path.write_bytes(b"X" + current_image[1:])
    verify(tampered, reject="digest mismatch")
    assert_image(verify(current), 2, 1, current_image)
    verify(old, reject="version")

    next_roles = make_signers()
    next_root = make_root(next_roles, 2, root_expires, first_roles["root"][:2])
    rotated = work / "rotated"
    next_image = b"Fixture after independently signed root rotation.\n"
    write_fixture(verifier, starter, rotated, {1: first_root, 2: next_root}, next_roles, 3, release_expires, next_image)

    # Let the first mirror deliver the authenticated rotation but withhold its
    # timestamp. The complete mirror must work after the rotation checkpoint.
    partial_rotation = work / "partial-rotation"
    copytree(rotated, partial_rotation)
    (partial_rotation / "metadata" / "timestamp.json").unlink()
    verify(partial_rotation, reject="timestamp.json")
    status = call(verifier, "status", "--state", state)
    if status["root_version"] != 2 or status["last_verified_sequence"] != 2:
        raise RuntimeError(f"root rotation checkpoint was lost or advanced release: {status}")
    verify(current, reject="not enough signatures")
    assert_image(verify(rotated), 3, 2, next_image)

    mismatched = work / "mismatched"
    write_fixture(
        verifier, starter, mismatched, {1: first_root, 2: next_root}, next_roles, 4, release_expires,
        b"Different image.\n", manifest_image=next_image,
    )
    verify(mismatched, reject="differs from the authenticated release manifest")
    status = call(verifier, "status", "--state", state)
    if status["last_verified_sequence"] != 3:
        raise RuntimeError(f"mismatched signed manifest advanced the release: {status}")
    print("Provider staging, exact-release gate, python-tuf verification, rotation, and signed target mismatch passed")


def check_image(verifier, starter, work, image):
    now = datetime.now(timezone.utc).replace(microsecond=0)
    roles = make_signers()
    root = make_root(roles, 1, now + timedelta(days=30))
    fixtures = work / "fixtures"
    kit = fixtures / "kit"
    write_kit(kit, root, image.name)
    approved = work / "approved"
    stage_image(verifier, starter, image, 2, approved)
    current = fixtures / "current"
    manifest = approved / MANIFEST
    write_mirror(current, {1: root}, roles, 2, now + timedelta(hours=2), approved / image.name, manifest)
    run(
        [sys.executable, starter / "check.py", "--verifier", verifier,
         "--kit", kit, "--repo", current, "--approved", manifest],
        check=True,
    )
    copyfile(manifest, fixtures / "approved.json")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--verifier", type=Path, required=True)
    parser.add_argument("--starter", type=Path, default=Path(__file__).resolve().parent)
    parser.add_argument("--export", type=Path, help="write disposable fixtures to a new directory")
    parser.add_argument("--image", type=Path, help="use an approved installer image for a disposable drill (requires --export)")
    args = parser.parse_args()
    if args.image is not None and (args.export is None or not args.image.is_file()):
        parser.error("--image needs an existing installer image and --export needs a new directory")
    with TemporaryDirectory(prefix="coldrelease-publisher-") as directory:
        work = Path(directory)
        verifier, starter = args.verifier.resolve(), args.starter.resolve()
        if args.image is None:
            check_publisher(verifier, starter, work)
        else:
            check_image(verifier, starter, work, args.image.absolute())
        if args.export is not None:
            try:
                args.export.mkdir()
                try:
                    copytree(work / "fixtures", args.export, dirs_exist_ok=True)
                except (OSError, KeyboardInterrupt):
                    rmtree(args.export)
                    raise
            except OSError as error:
                parser.exit(1, f"fixture export: {error}\n")
            print(f"Wrote disposable fixtures to {args.export}")
