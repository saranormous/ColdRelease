"""Check a signed TUF export against the provider's approved build manifest."""

import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys
from tempfile import TemporaryDirectory


def read_object(path):
    # This input is a small local JSON document from the provider's CI.
    with path.open("rb") as stream:
        data = stream.read(4097)
    if len(data) > 4096:
        raise ValueError(f"{path} exceeds the 4 KiB document limit")
    result = json.loads(data)
    if not isinstance(result, dict):
        raise ValueError(f"{path} must contain a JSON object")
    return result


def check(verifier, kit, repo, approved):
    expected = read_object(approved)
    policy = read_object(kit / "policy.json")
    if any(expected.get(key) != policy.get(key) for key in ("project", "target")):
        raise ValueError("the approved build and trust kit refer to different project or image identities")
    if not isinstance(expected.get("project"), str) or not isinstance(expected.get("target"), str):
        raise ValueError("the approved build needs a project and target")
    seq = expected.get("sequence")
    digest = expected.get("sha512")
    if type(seq) is not int or not 1 <= seq <= 2**53 - 1:
        raise ValueError("the approved build needs a positive release sequence")
    if not isinstance(digest, str) or not re.fullmatch(r"[0-9a-f]{128}", digest):
        raise ValueError("the approved build needs a lowercase SHA-512 digest")

    with TemporaryDirectory(prefix="coldrelease-staging-check-") as directory:
        state = Path(directory) / "state"
        subprocess.run(
            [verifier, "init", "--kit", kit, "--state", state],
            check=True, stdout=subprocess.DEVNULL,
        )
        result = subprocess.run(
            [verifier, "verify", "--state", state, "--repo", repo, "--minimum-sequence", str(seq)],
            check=True, stdout=subprocess.PIPE, text=True,
        )
        receipt = json.loads(result.stdout)

    if any(receipt.get(key) != expected[key] for key in ("project", "sequence", "sha512")):
        raise ValueError("the verified release differs from the provider's approved build")

    # The verified copy was disposable. This evidence is for CI, without a
    # path that could be mistaken for a retained recovery image.
    return {key: receipt[key] for key in ("project", "sequence", "sha512", "root_version", "metadata_expires")}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--verifier", default=os.environ.get("COLDRELEASE", "coldrelease"))
    parser.add_argument("--kit", type=Path, required=True)
    parser.add_argument("--repo", type=Path, required=True)
    parser.add_argument("--approved", type=Path, required=True, help="manifest from the provider's trusted build output")
    args = parser.parse_args()
    try:
        result = check(args.verifier, args.kit, args.repo, args.approved)
    except subprocess.CalledProcessError as err:
        print(f"staging gate: ColdRelease {err.cmd[1]} failed", file=sys.stderr)
        sys.exit(1)
    except (OSError, ValueError, KeyError) as err:
        print(f"staging gate: {err}", file=sys.stderr)
        sys.exit(1)
    print(json.dumps(result, indent=2))
