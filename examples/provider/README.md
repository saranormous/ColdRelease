# ColdRelease provider starter

Stage one recovery image, sign it with your TUF publisher, and check the export against the exact build you approved.

## Use it in your pipeline

On the runner you’ll need ColdRelease, a Linux shell, GNU coreutils, and Python 3. If the verifier is outside your PATH, set `COLDRELEASE` to its path.

1. Choose a release number and stage the image in a new directory.

   ```sh
   ./stage.sh example-recovery 17 build/recovery.img approved-targets
   ```

2. Publish `approved-targets/recovery.img` and `approved-targets/coldrelease.json` as top-level TUF targets. Keep the approved manifest with your trusted build outputs. Use separate TAP 21 ML-DSA-65 keys for all four roles, with at least two signatures for root and targets. Have the targets signers check the project, release number, and digest. [TAP 21](https://github.com/theupdateframework/taps/blob/master/tap21.md)
3. Export the signed files to a test mirror. Check them using an independently provisioned kit and the original approved manifest.

   ```sh
   python3 check.py --kit /trusted/pilot-kit --repo ./staging-mirror \
     --approved approved-targets/coldrelease.json
   ```

   The check prints the project, release number, image digest, root version, and expiry. It uses scratch space for temporary state and a full image copy. To retain the verified file for installation, use the operator runbook. Check the backup mirror, too.

For TUF-on-CI, try a disposable repository first. Confirm your signing backend supports ML-DSA-65 in all four roles and keep the keys in that system. [TUF-on-CI signer manual](https://github.com/theupdateframework/tuf-on-ci/blob/main/docs/SIGNER-MANUAL.md)

## Run the publisher demo

The packaged demo uses python-tuf, disposable keys, and sample images. It tests the starter and verifies the result with ColdRelease.

```sh
python3 -m venv .venv
.venv/bin/python -m pip install -r requirements-demo.txt
.venv/bin/python demo.py --verifier /path/to/coldrelease
```

From a source checkout, use `make check-publisher` with the test dependencies in the contributor guide.

### Export fixtures for an integration

Pass `--export` to save a test bundle in a new directory.

```sh
.venv/bin/python demo.py --verifier /path/to/coldrelease --export ./fixtures
```

The export includes a public test kit in `kit/` and the approved manifest in `approved.json`. The images are inert. Regenerate the bundle after two hours, when the release metadata expires.

| Mirror | Expected result |
| --- | --- |
| `current/` | Accept release 2. The staged image’s SHA-512 matches `approved.json`. |
| `old/` | Reject because the release is below the kit’s minimum. |
| `tampered/` | Reject because the image digest differs from the approved one. |

Use fresh state for each mirror you test on its own. Pass all three in order to test fallback.

```sh
work=$(mktemp -d)
coldrelease init --kit ./fixtures/kit --state "$work/state"
coldrelease verify --state "$work/state" \
  --repo ./fixtures/old --repo ./fixtures/tampered --repo ./fixtures/current
```

Give the path from the receipt to the next tool. For a boot test, use a separately approved image that the installer can boot. To test your own publisher, follow the pipeline steps above with its signed export.

## Test an installer image

Pick one finished image from your build or a release you’ve already authenticated. Use the demo’s disposable signing keys to build a test bundle from that file. It runs the same approval check as the pipeline example. Give the operator the test kit and bundle, then have them verify the image with the primary mirror missing.

From the unpacked starter, with the Python environment above:

```sh
verifier=/path/to/coldrelease
iso=/path/to/approved-x86_64.iso
work=$(mktemp -d)
.venv/bin/python demo.py --verifier "$verifier" --image "$iso" --export "$work/bundle"
"$verifier" init --kit "$work/bundle/kit" --state "$work/operator-state"
"$verifier" verify --state "$work/operator-state" \
  --repo "$work/unavailable" --repo "$work/bundle/current" >"$work/receipt.json"
verified_image=$(python3 -c 'import json, sys; print(json.load(sys.stdin)["path"])' <"$work/receipt.json")
cmp "$iso" "$verified_image"
qemu-system-x86_64 -m 768 -nic none -boot d -cdrom "$verified_image"
```

From source, build with `make build` and replace `demo.py` with `scripts/check-publisher.py --starter examples/provider`. Use the pinned test dependencies in the contributor guide. The example QEMU command is for an x86-64 ISO. For other image types, give the verified path to the installer you normally use.

In the reference run, the verified Alpine Linux 3.24.4 Virtual ISO reached its login prompt in QEMU 10.0.13 with networking disabled. The file from the receipt matched the original ISO byte for byte. [Alpine Virtual releases](https://dl-cdn.alpinelinux.org/alpine/v3.24/releases/x86_64/)

The exported bundle has a two-hour expiry and uses release number 2. Keep its keys and kit in the lab. For a provider pilot, repeat the same handoff with a staging export from your own signer and give a second operator the kit through the channel you plan to use during recovery.
