# Connect inventory reports to a ColdRelease drill

From a Linux source checkout with Go 1.27 or later, run `make inventory-demo`. It verifies a sample image and writes `inventory-demo/inventory.json` and `inventory-demo/pqcc-inventory.csv`. Find its inputs in `inventory-demo/evidence/`. To run it again, pick a new directory with `make inventory-demo OUT=second-demo`.

From an unpacked release, try `./coldrelease-inventory --config examples/inventory/inventory.json`.

## Use your own reports

1. Build both tools with `make build`.
2. Copy the [sample configuration and reports](../examples/inventory/) to your workspace. Match each project ID to its trust kit. Map each report to a project.
3. Put the reports and any receipts beside the configuration or in a subdirectory.

```sh
./bin/coldrelease-inventory --config /path/to/inventory.json > inventory-report.json
./bin/coldrelease-inventory --config /path/to/inventory.json --format workbook-csv > pqcc-inventory.csv
```

The JSON records each finding’s role, source file, and evidence pointer. It hashes the source files with SHA-256 and counts findings per file. An empty import means the tool found no supported observations in that input. The CSV matches the 18 columns of the workbook’s **Example Inventory** tab. Copy the rows into your workbook and leave `pqc_needs` at **Unknown / May Need Attention** until an owner reviews the evidence. [PQC Inventory Workbook](https://pqcc.org/pqc-inventory-workbook/)

| Format | What it reads |
| --- | --- |
| `cbom` | Cryptographic components and references declared in CycloneDX 1.6 or 1.7 JSON, such as CBOMkit or Sonar exports. |
| `testssl` | Offered forward-secrecy groups and KEMs, plus observed certificate signatures and public keys, from flat `testssl.sh --jsonfile` output. Fields vary by version and checks. |
| `ssh-audit` | Offered key exchange, host authentication, ciphers, and MACs from `ssh-audit --json` for one server or a list. Includes a certificate CA when present. |
| `dependencies` | Manual entries for release signing, host and firmware verification, managed providers, and other trust dependencies. Use `"algorithm": "Unknown"` if you lack evidence. |

[CBOMkit](https://github.com/cbomkit/cbomkit) · [CycloneDX CBOM](https://cyclonedx.org/capabilities/cbom/) · [testssl.sh](https://github.com/testssl/testssl.sh) · [ssh-audit](https://github.com/jtesta/ssh-audit)

## Attach a drill

Save the successful JSON from a [recovery drill](recovery.md). Add `drill` to the matching project with `receipt` (relative filename), `ran_at` (actual drill time in UTC, RFC 3339), and optional `notes`. The demo’s `evidence/` directory has an example.

The importer checks the project ID and whether the recorded time falls before metadata expiry. It records the release number, root version, image digest, and receipt hash. Treat receipts as records supplied by the operator and keep them with your internal inventory. Verify on the trusted recovery machine each time you’re about to install an image. [Codex playbook](codex-playbook.md)
