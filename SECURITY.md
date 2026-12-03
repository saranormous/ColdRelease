# Security model

ColdRelease assumes attackers can forge RSA and elliptic-curve signatures and can change, replay, mix, or withhold files on a mirror. TUF checks the signed metadata and root chain. ColdRelease requires an ML-DSA-65 root policy at setup and on every rotation.

Verification relies on an authenticated kit, a trusted verifier and recovery host, trusted time, durable private state, secure hashes and ML-DSA, and independent key custody. Signed metadata identifies the bytes the release team approved. The publisher is responsible for the build. The operator is responsible for the boot chain and keeping the verified file safe through installation.

A mirror can hold back a release until the available metadata expires. The kit sets the starting release floor. A restored snapshot can roll back the root and checkpoint together. If you suspect a reset, get an authenticated current kit with a suitable release floor. [Recovery runbook](docs/recovery.md)

Use ColdRelease for isolated drills while its trust model and state handling get independent review.

## Report a security issue

Use the repository’s private **Report a vulnerability** form once it’s enabled. If it’s unavailable, ask a maintainer for a private contact before sharing details. Include the verifier version, platform, what you expected, and a minimal example with disposable data. Keep production keys and artifacts private. Maintainers should enable private reporting before inviting pilots.
