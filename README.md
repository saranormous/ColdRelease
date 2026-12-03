# ColdRelease

ColdRelease checks a Linux recovery image offline when the usual release channel is down or suspect. Ahead of time, put an authenticated verifier and trust kit on a clean recovery machine. During an outage, bring the image and its signed metadata from any available mirror or USB drive. Install the copy ColdRelease verifies. [Start here](docs/start-here.md)

## Try the drill

Unpack a Linux release package and run `./try-demo.sh`. From source on Linux with Go 1.27 or later, run `make drill`. Both use disposable keys and sample images to show what happens with a good release, an old or damaged release, and a mirror that fails. The first source build may download dependencies. Verification reads local files.

To run the drill by hand, build the verifier and generate a test kit and mirror.

```sh
make build
work=$(mktemp -d)
go run -buildvcs=false ./cmd/drill-fixtures "$work/exercise"
./bin/coldrelease init --kit "$work/exercise/kit" --state "$work/state"
./bin/coldrelease verify --repo "$work/exercise/current" --state "$work/state"
./bin/coldrelease status --state "$work/state"
```

On success, `verify` prints a JSON receipt with the release number, SHA-512 digest, metadata expiry, and path to the verified image. Use the path from that run. Verification errors go to stderr with exit code 1. Syntax errors return 2. `status` shows the saved checkpoint.

## Why this exists

The threat model assumes someone can forge RSA and elliptic-curve signatures and tamper with downloads. ColdRelease uses The Update Framework (TUF) for signed metadata, expiry, and key rotation. It adds an ML-DSA-65 policy, a minimum release number, a saved checkpoint, and a drill for getting the verified image into your usual installer. If your updater already handles those steps, try the drill with it. [Security model](SECURITY.md) · [TUF](https://theupdateframework.io/) · [go-tuf](https://github.com/theupdateframework/go-tuf)

## Use it with your release process

- **Operators** can [verify an image and handle failures](docs/recovery.md) or [set up a fleet](docs/fleet.md).
- **Publishers** can [stage an image and check a signed export](examples/provider/README.md) with their [existing TUF tooling](docs/publisher.md).
- **Contributors** can [bring a test bundle or try an integration](docs/pilot.md#try-an-integration), [run the tests](CONTRIBUTING.md), or [read the recovery model](formal/README.md).
- **Inventory teams** can [match crypto findings to drill receipts](docs/inventory.md). In Codex, paste the [playbook](docs/codex-playbook.md) or invoke [`$coldrelease-readiness`](.agents/skills/coldrelease-readiness/SKILL.md).
- **Maintainers** can [build and check a prerelease](docs/releasing.md) or [find people to run a pilot](docs/launch.md).

ColdRelease is a prototype for isolated drills. A supported pilot still needs an independent review and two external operator drills. The code is licensed under Apache 2.0.
