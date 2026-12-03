# ColdRelease v0.1.0-rc.2 validation

Run on December 3, 2026, with Go 1.27.4 and pinned Python TUF test dependencies.

- `make check` passed race tests, the CLI drill, inventory import, and shell setup with two host profiles.
- Preflight found a missing mirror, an expired root, and a clock behind the checkpoint. The test compared state before and after.
- The packaged provider demo ran successfully. The approval check rejected a different valid release. The Python publisher test also covered root rotation and a signed manifest for different bytes.
- The x86-64 and ARM64 packages passed the drill without a compiler. ARM64 ran under QEMU. The x86-64 package also passed the provider demo.
- TLC explored 1,934 states for the previous candidate. The model covers the acceptance and checkpoint rules used by this release.

| Archive | SHA-256 |
| --- | --- |
| `coldrelease-v0.1.0-rc.2-linux-amd64.tar.gz` | `9001e8635bc193fe03c2f2bff96a71e972488ff04068cb75c2f18a559cfd4f7b` |
| `coldrelease-v0.1.0-rc.2-linux-arm64.tar.gz` | `e0d699bc9460ce585839f2d7605e4639c54ab60e046d2a24f7634c02b73634f3` |
| `coldrelease-provider-starter.tar.gz` | `5b6998f2c1f17fe50682a5207252c41c762cc42bec719bff21eb14afb7322454` |

The publisher test used disposable keys and images. A drill with a provider’s own signer, a real image, and a second operator is still ahead. [Pilot plan](docs/pilot.md)
