# Invite people to try a recovery drill

Start with `./try-demo.sh` from the Linux package. Give two operators with different setups a test kit, one approved image, and the runbook. Have them work from it without coaching.

> Your usual release site is down. Can you still verify the fix? Try the ColdRelease demo, then bring one test image from a publisher you use. Tell us how long it took and where you needed help.

## Ask three people to test it

1. **An on-call generalist** at an appliance or infrastructure team. Ask them to get through the demo, then verify one test image with the first mirror down.
2. **A TUF or TUF-on-CI maintainer.** Ask them to try the independent publisher test, review the four-role ML-DSA policy, and flag the first mismatch with a repository they ship. [TUF community](https://theupdateframework.io/community/)
3. **An image release engineer.** Flatcar already ships signed disk images. Ask an engineer and a separate operator to try a test export and offline handoff. An embedded fleet operator from Uptane would give a different test. [Flatcar image verification](https://www.flatcar.org/docs/latest/setup/releases/verify-images/) · [Uptane community](https://uptane.org/learn-more/participate)

## Decide what to improve

- Time the packaged demo from unpacking to a successful result.
- For a real image, time finding the kit, getting the bundle, and running the check separately.
- Count operators who finish unaided with the first mirror down and an old bundle in the mix.
- Ask which tools teams already use to sign and deliver images.

Fix the hardest step the first two teams share. Add a regression check and ask the next operator to try the same drill. A generalist should be able to follow the safe path, and anyone should be able to rerun the demo. [Alex Stamos on safe defaults](https://blackhat.com/docs/us-14/materials/us-14-Stamos-Building-Safe-Systems-At-Scale-Lessons-From-Six-Months-At%20Yahoo.pdf#page=20) · [Andrej Karpathy’s autoresearch](https://github.com/karpathy/autoresearch)

Label the first release a pilot. Publish the source and tested Linux packages together, with private vulnerability reporting enabled. [Release checklist](releasing.md) · [Pilot criteria](pilot.md) · [Adoption risks](critique.md)
