# ColdRelease in plain language

If your usual software download is down or you can’t trust it, ColdRelease helps you check a recovery image from another source. It checks who approved the image, whether the file has changed, and whether the release is new enough for the incident. It can do all three offline.

A **trust kit** tells ColdRelease whose signatures to accept and how old a release can be. Get the kit and verifier onto a trusted Linux machine before you need them, while you can still confirm where both came from. A **bundle** is the image and the files ColdRelease uses to check it. You can get one from a backup mirror, a registry, or a USB drive.

## Use it in three steps

1. **Set up early.** Ask the release team for the approved verifier and kit. Install both and try a practice run.
2. **Get the release number and bundle.** During an incident, ask the incident lead for the minimum release number. Get the bundle from an available source.
3. **Check the image.** ColdRelease prints the path to the verified copy. Use that file in your usual installer. If verification fails, report the reason or try a complete bundle from another source.

To practice, unpack the Linux package and run `./try-demo.sh`. You’ll see a good image pass, bad ones fail, and a backup mirror work. The source checkout has the same exercise under `make drill`. [Recovery commands](recovery.md)

## Pick the setup that fits

| Your setup | What to do |
| --- | --- |
| One machine | Keep a trusted kit and a printed runbook. Bring in the bundle and verify it locally. |
| Small IT team | Keep one kit per product and two sources for each bundle. Use your usual management tool to set up the recovery machines. |
| Managed fleet | Use the setup script or Ansible. Each recovery machine keeps its own kit and record of the last release it verified. A shared mirror can serve the whole fleet. |
| Trusted deployment controller | Verify once on the controller, then deliver the exact verified bytes through a trusted path. Give disconnected systems a way to verify locally. |

Use a separate kit and verification state for each product on a Linux recovery machine. [Fleet setup](fleet.md)

## Make the first minutes count

Before an outage, decide who can approve a release, where the kit lives, and where to find a backup bundle. During the drill, time booting, getting the files, and checking the image separately. Fix the step that takes longest.
