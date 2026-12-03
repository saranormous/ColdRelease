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
