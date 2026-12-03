# ColdRelease v0.1.0-rc.2

ColdRelease checks a Linux recovery image offline with a post-quantum trust kit you set up in advance. For this pilot, try getting a verified image while the usual release source is unavailable.

- Unpack the x86-64 or ARM64 package and run `./try-demo.sh`. The demo uses disposable keys and sample images to show a good release, a refusal, and mirror fallback.
- The provider starter stages the image and the manifest from `coldrelease manifest`. It checks the signed TAP 21 TUF export against the approved release number and digest. The python-tuf test covers signing, verification, and a mismatched image and manifest.
- `coldrelease preflight` is a read-only check of the installed root and its expiry, the clock against the checkpoint, and access to mirror paths.
- Set a minimum release number and try mirrors in order. Use shell or Ansible to set up a fleet, and the inventory importer to link crypto findings to drill receipts.

Use this prerelease for isolated drills. A real recovery depends on a clean host and boot chain, an independently authenticated kit and verifier, sound signing policies, trusted time, and protected state.

Try the demo, then bring one test image. Tell us how long verification took and where you needed help. [Report security issues privately](SECURITY.md#report-a-security-issue)
