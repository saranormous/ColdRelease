# Pilot and community review

Give a release engineer and a second operator one approved image, a test kit, and the runbook. Start with the primary mirror unavailable. See whether the operator can get a verified copy in 30 minutes without help. Then try an old bundle and a simulated loss of local state.

Before calling the pilot supported, get an independent design review and publish how you addressed its findings. Compare packages from two clean, independently run builds. Share results from two teams with different publishers, with their permission. Ask the TUF community to review TAP 21 interoperability and rotation, and send shared fixes upstream. Enable private vulnerability reporting before going public. [TUF community](https://theupdateframework.io/community/) · [Pilot invitation](launch.md)

## Try an integration

- **Publishers** can start with one bootable image from CI, exercise the offline handoff with disposable keys, then repeat with their own signing backend. Record your publisher, signer, and export steps. [Installer image recipe](../examples/provider/README.md#test-an-installer-image)
- **Verifier, fleet, and installer teams** can try the [signed test fixtures](../examples/provider/README.md#export-fixtures-for-an-integration) for rejection and fallback. Then give a second operator a real test image on a disposable machine and see whether the exact verified file reaches the installer.
- **Inventory teams** can [attach a drill receipt](inventory.md#attach-a-drill) and check that it lands on the right product, release, and time.

## Local validation

We ran the CLI drill, race tests, and root-policy fuzzing. The verifier checked a 128 MiB image with network syscalls blocked. Two builds on one machine, with separate directories and caches, produced matching binaries.

The independent python-tuf test accepts a current release and rejects tampering and rollback. It saves a valid root rotation from an incomplete mirror, rejects the old signatures, and accepts the new release from a complete mirror. External operator drills, provider pipeline tests, and independent rebuilds are still ahead. [Rerun the publisher test](../CONTRIBUTING.md#independent-publisher-check)

## Feedback template

Use the **Recovery drill feedback** issue form to share what you saw.

- Publisher and signer versions, mirror layout, and a short recipe.
- Time to find the kit, establish trusted time, and verify the image.
- The first step that needed help and what happened after you retried or replaced lost state.
- Whether the installer got the verified file and what your existing tools already cover.

Share a summary. Keep raw inventories, production details, and internal receipts private.
