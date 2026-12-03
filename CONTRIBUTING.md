# Contributing

Run `make check` on Linux with Go 1.27 or later and a C toolchain for race testing. Use `make build` for the standalone verifier or `make drill` to try the CLI workflow.

| Where | What lives there |
| --- | --- |
| `cmd/coldrelease` | CLI commands and receipts |
| `internal/recovery` | Policy, local repositories, checkpoints, and image verification |
| `internal/testrepo` and `cmd/drill-fixtures` | Disposable TUF fixtures |
| `scripts/drill.sh` | CLI drill |
| `cmd/coldrelease-inventory` and `internal/inventory` | Report imports and JSON/CSV output. Try `make inventory-demo`. |

Add a fixture for a compatibility or security case your change needs to cover. If the threat model changes, explain the guarantees in the pull request and update the runbook. Send signature verification fixes to the dependency that owns them. [Private security reporting](SECURITY.md#report-a-security-issue)

Run the root-policy fuzzer for 30 seconds.

```sh
go test ./internal/recovery -run '^$' -fuzz '^FuzzRootPolicy$' -fuzztime 30s
```

## Independent publisher check

Run this when changing TUF policy, root rotation, or repository layout. The test signs TAP 21 metadata with python-tuf and securesystemslib and verifies it with the Go CLI.

```sh
test_env=$(mktemp -d)
python3 -m venv "$test_env/venv"
"$test_env/venv/bin/python" -m pip install --only-binary=:all: -r scripts/publisher-test-requirements.txt
make check-publisher PYTHON="$test_env/venv/bin/python"
```

After the build, export the fixtures to use with another tool.

```sh
"$test_env/venv/bin/python" scripts/check-publisher.py --verifier bin/coldrelease \
  --starter examples/provider --export "$test_env/fixtures"
```

The starter lists the expected results. Share a repeatable recipe and what happened. [Test cases](examples/provider/README.md#export-fixtures-for-an-integration) · [Integration pilot](docs/pilot.md#try-an-integration)

Use `make check-fleet` with Ansible Core to test two host profiles. Use `make check-model TLC_JAR=/path/to/tla2tools.jar` to run the recovery model. [Model scope](formal/README.md)

## Rebuild a Linux release package

Build from the same source version and Go toolchain on both machines. Run `make package ARCH=amd64` or `make package ARCH=arm64` and compare the SHA-256 checksums in `dist/`. Packages omit build paths, timestamps, and user IDs and include test fixtures. Unpack each archive and run `./try-demo.sh`.
