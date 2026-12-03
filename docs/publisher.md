# Publish a recovery image

Use a dedicated TUF repository. Each trust kit pins one project and image filename. Use separate ML-DSA-65 keys for all four TUF roles under TAP 21. Root and targets each require at least two signatures. For a pilot, give three custodians separate root keys and keep those keys offline. Have two independent targets signers approve each release. Give timestamp and snapshot their own keys. [TAP 21](https://github.com/theupdateframework/taps/blob/master/tap21.md)

The provider starter stages an image and checks that the signed export matches your approved build. If you use TUF-on-CI or another publisher, check that your signer supports ML-DSA-65 for every role. Exercise the export with your actual configuration. [Provider starter](../examples/provider/README.md) · [TUF-on-CI](https://github.com/theupdateframework/tuf-on-ci)

## Authorize both files as top-level targets

Stage the exact image you plan to ship and generate `coldrelease.json` next to it. Use the project and filename from the kit. Assign a higher release number when you authorize different bytes, even if you’re reissuing an older build. You can reuse the number when refreshing metadata for the same release.

```sh
install -m 0644 build/recovery.img publisher/targets/recovery.img
coldrelease manifest --project example-recovery --sequence 17 \
  --image publisher/targets/recovery.img > publisher/targets/coldrelease.json
```

Have the targets signers check the project, release number, and SHA-512 digest in the manifest. Include the image and manifest as top-level targets in the signed TUF metadata. Export the bundle to a test mirror. Verify it with an independently provisioned kit and set the minimum to the approved release number. Compare the receipt’s number and digest with the approved build before publishing. `make check-publisher` runs an example with an independent TUF signer.

Copy the signed repository with this layout.

- `metadata/timestamp.json` and its snapshot and targets metadata. Preserve versioned names when consistent snapshots are enabled.
- `metadata/<version>.root.json` for every rotation after the oldest kit in use. A gap breaks the rotation chain.
- `targets/` with the image and manifest, named for the publisher’s snapshot mode. TUF target hashes may use SHA-256 or SHA-512. The manifest uses SHA-512 for the image.

Keep both targets at the top level, without delegations. ColdRelease v0 accepts up to 1 MiB per metadata file, 4 KiB for the manifest, and 16 GiB for the image.

## Provision the trust kit

Put the authenticated root in `kit/root.json`. Save the project, exact image filename, and minimum release number in `kit/policy.json`.

```json
{
  "version": 1,
  "project": "example-recovery",
  "target": "recovery.img",
  "minimum_sequence": 17
}
```

Get the kit and verifier to operators through an independently authenticated handoff before an outage. Record where they came from and what release floor you set. Practice replacing a lost or restored kit with an authenticated current root and a floor that includes the last authorized checkpoint.

Set metadata expiry based on how fast you can refresh a mirror and reach disconnected operators. Measure how long an old bundle can stay valid and how long it takes to deliver a fresh one.
