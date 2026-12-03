"""Rehearse Ansible enrollment and verification with two local host profiles."""

import argparse
import json
import os
from pathlib import Path
from subprocess import run
import sys
from tempfile import TemporaryDirectory


def execute(args, cwd, env, expected_failure=None):
    result = run(args, cwd=cwd, env=env, text=True, capture_output=True, check=False)
    if expected_failure is None and result.returncode == 0:
        return result.stdout
    if expected_failure and result.returncode != 0 and expected_failure in result.stdout:
        return result.stdout
    raise RuntimeError(f"unexpected result from {args}:\n{result.stdout}\n{result.stderr}")


def run_checks(root, work, go, ansible, verifier):
    env = os.environ.copy()
    for name in ("local", "remote"):
        temp = work / name
        temp.mkdir()
        env[f"ANSIBLE_{name.upper()}_TEMP"] = str(temp)
    env["ANSIBLE_NOCOLOR"] = "1"
    evidence = work / "bundle"
    execute([go, "run", "-buildvcs=false", "./cmd/drill-fixtures", str(evidence)], root, env)

    directories = {host: str(work / f"private {host}") for host in ("node-a", "node-b")}
    inventory = work / "inventory.json"
    inventory.write_text(json.dumps({
        "all": {"children": {"coldrelease_fleet": {
            "hosts": {host: {"coldrelease_directory": path} for host, path in directories.items()},
            "vars": {
                "ansible_become": False,
                "ansible_connection": "local",
                "ansible_python_interpreter": sys.executable,
                "coldrelease_binary": str(verifier),
                "coldrelease_kit": str(evidence / "kit"),
                "coldrelease_repositories": [str(evidence / "tampered"), str(evidence / "current")],
            },
        }}},
    }), encoding="utf-8")

    def play(name, *extra, expected_failure=None):
        args = [ansible, "-i", str(inventory), str(root / "fleet" / f"{name}.yml"), *extra]
        return execute(args, root, env, expected_failure)

    play("provision", "-e", "coldrelease_enroll=true")
    output = play("verify", "-e", "coldrelease_minimum_sequence=2")
    if output.count("Trying next repository") != 2:
        raise RuntimeError(f"expected ordered fallback for both nodes: {output}")
    for directory in directories.values():
        state = str(Path(directory) / "state")
        status = json.loads(execute([str(verifier), "status", "--state", state], root, env))
        if status["last_verified_sequence"] != 2:
            raise RuntimeError(f"unexpected host checkpoint: {status}")

    checkpoints = [Path(directory) / "state" / "state.json" for directory in directories.values()]
    snapshots = [path.read_bytes() for path in checkpoints]
    play("provision")
    if [path.read_bytes() for path in checkpoints] != snapshots:
        raise RuntimeError("reprovisioning overwrote a verification checkpoint")

    first_state = checkpoints[0].parent
    first_state.rename(work / "removed-state")
    play("provision", "--limit", "node-a", "-e", "coldrelease_enroll=true",
         expected_failure="Preserve prior state")
    if first_state.exists():
        raise RuntimeError("reprovisioning replaced the lost state for an enrolled host")
    print("Two host profiles provisioned and verified; re-run preserved checkpoints; lost state blocked enrollment.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--go", default="go")
    parser.add_argument("--ansible", default="ansible-playbook")
    parser.add_argument("--verifier", type=Path, required=True)
    options = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    with TemporaryDirectory(prefix="coldrelease-fleet-") as directory:
        run_checks(root, Path(directory), options.go, options.ansible, options.verifier.resolve())
