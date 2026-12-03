# ColdRelease project critique

ColdRelease has a narrow job. A provider already ships a recovery image, and an operator needs to verify a copy when the usual release site is down or suspect. TUF handles signed metadata and key rotation. ColdRelease adds a release checkpoint, a way to check the signed export against the approved build, and a drill for handing the checked file to the installer. Teams with an existing recovery path can borrow the drill. [The Update Framework](https://theupdateframework.io/)

## What could stop adoption

| Problem | What to try |
| --- | --- |
| Getting a trusted kit, host, clock, and checkpoint ready | Watch a generalist start from power-on, then repeat after simulated disk loss. A restored checkpoint can look valid and still be stale. |
| Signing outside the normal pipeline | Time one export using a provider’s own backend. Check support for ML-DSA-65 across all four roles and two approvals for root and targets. |
| Stale media or a missing mirror | Rehearse with an old bundle and the primary offline. Give someone ownership of fresh media and the incident release number. |
| Getting the exact verified bytes into the installer | Time copying, checking, and installing separately. Check disk space and confirm what file the installer opened. |
| Too much to learn before trying it | Start with the packaged demo. Point teams to inventory, fleet tooling, and the model when they need them. |
| Local tests are the bulk of the evidence | Get two unaided field drills and an independent review before recommending production use. |

If the first two providers need major pipeline changes to produce a test export, simplify that step before expanding the project.

## First provider to invite

**Flatcar Container Linux** already documents GPG RSA signatures for its disk images. Try one QEMU image in a disposable TUF repository. Ask a release engineer to publish it and a separate operator to verify it using a kit and backup mirror. Time the two jobs separately. [Flatcar supply-chain guide](https://www.flatcar.org/docs/latest/security/supply-chain/) · [Release guide](https://www.flatcar.org/docs/latest/devguide/release-guide/) · [Flatcar Office Hours](https://github.com/flatcar/Flatcar#office-hours)

A provider you know who can bring a real image and an operator is also a good first test. **Toradex Torizon** already offers offline updates through Uptane. Ask what their existing workflow covers and where an independent recovery check would help. [Torizon updates](https://developer.toradex.com/torizon/torizon-platform/torizon-updates/torizon-updates-overview/)

### Pilot invitation for Flatcar

> Could a release engineer and an operator try one QEMU image with us? We’d stage it in a test TUF repo, take the primary mirror out of the drill, and see how long it takes the operator to verify and use the backup copy.
