# Recovery runbook

## Before the outage

1. Get the verifier and kit through an independently authenticated handoff and put them on a trusted Linux recovery machine. Record where the kit came from, its root version, and the minimum release number.
2. Pick a fresh state path under a private directory on trusted storage that survives a reboot.
3. Verify a known release and open that exact file in your usual installer. Time the drill and have a second operator try it.

```sh
coldrelease init --kit /trusted/kit --state /trusted/recovery-state
```

Run `preflight` to check the installed root and each local mirror’s layout.

```sh
coldrelease preflight --state /trusted/recovery-state \
  --repo /import/primary --repo /import/alternate
```

The report shows the root version and expiry, whether the clock is behind the last checkpoint, and whether each mirror has readable timestamp metadata and a targets directory. Preflight is read-only and returns 1 if a check fails. Verification may still recover an expired root through a complete authenticated rotation chain. Run the full drill to check the signatures, image, and installer handoff.

## During the outage

1. Establish trusted system time. ColdRelease uses the machine’s clock and can detect some backward jumps by checking it against saved state.
2. Copy the mirror’s `metadata/` and `targets/` directories to a local path. Keep the kit and state on trusted storage.
3. Get the incident’s minimum release number from the authorized release team. Verify the bundle, then use the path from this run’s successful receipt. Keep that copy on trusted storage through installation.

```sh
coldrelease verify --state /trusted/recovery-state --minimum-sequence 42 \
  --repo /import/primary --repo /import/alternate
```

Replace `42` with your incident release number. List local mirrors in the order you want to try them. ColdRelease holds one state lock across attempts and skips missing or rejected mirrors. A local state, clock, or write error stops the run. It prints one JSON receipt on success and sends mirror errors to stderr. The incident minimum can only raise the floor for this run. A verified release advances the saved checkpoint.

| If you see | What to do |
| --- | --- |
| Expired metadata or a clock that went backward | Fix the clock using your trusted procedure. If the metadata has expired, get a freshly signed bundle. |
| Release below the minimum or saved checkpoint | Get the approved release from another mirror or the release team. Keep the state. |
| Digest, size, signature, or key policy error | Save the error and its source. Try another bundle or contact the release team. |
| Missing metadata or image | Copy a complete mirror. Keep state so any trusted root updates survive the retry. |
| State locked | Wait for the other ColdRelease process to finish, then retry. |
| State lost, restored, or suspect | Start again with an independently authenticated kit with the latest approved root and a suitable release floor. A restored snapshot can look valid and still be stale. |
| Out of space or interrupted write | Free space on trusted storage and retry the same bundle. Keep `state.json`. Remove leftover `.image-*`, `.state-*`, or `.tuf-*` files only after checking that the verifier has stopped. |

State holds one verified copy per image digest. Remove old `verified-*.img` files when the installer is done with them, and keep the checkpoint. The signed metadata must still be current when you rely on the receipt.

## Share a registry

A registry or mirror can carry the same signed repository for many teams. Give operators the verifier and root through a trusted handoff and practice getting the files somewhere else. A mirror can withhold updates. [Publisher guide](publisher.md)

- Independent machines verify locally and keep their own checkpoints. They can do this offline.
- A trusted deployment controller can verify once and distribute the exact bytes over an authenticated path. Give disconnected machines a local option.

Keep receipts for your audit trail. The signed repository and verifier state establish authorization at the point of use. [Fleet setup and dispatch](fleet.md)
