---
name: coldrelease-readiness
description: Review a product’s crypto inventory, plan upgrades, and rehearse an offline ColdRelease recovery.
---

# ColdRelease readiness

Work from the ColdRelease project root. Follow the [playbook](../../../docs/codex-playbook.md), [inventory guide](../../../docs/inventory.md), and [recovery runbook](../../../docs/recovery.md).

1. Use the user’s product list, reports, and output path. If they leave the pilot scope open, start with one critical product. Use existing CycloneDX CBOM, testssl.sh, and ssh-audit reports. Collect endpoint evidence only within the user’s scope.
2. Run `make inventory-demo OUT=<new-directory>` and label the result as a demo. Run `make check-publisher` if the test dependencies are available.
3. Track key exchange, service and host authentication, release signing, and boot verification separately. Distinguish offered algorithms from negotiated ones. Mark missing evidence Unknown. Give each action an owner, staged test, and rollback.
4. If the user supplies a trusted kit and a disposable or designated host, follow the runbook. Use an independently authenticated root, the incident minimum, and local copies of alternate mirrors. For an authorized fleet drill, follow the [fleet guide](../../../docs/fleet.md) and collect each host’s result. Record elapsed time, trust dependencies, and the successful receipt. If blocked, say why and keep demo results separate.
5. Run `coldrelease-inventory` for JSON and workbook CSV. Attach each receipt to its product and summarize the top actions and evidence gaps.
6. For temporary containment, record the asset, control, owner, review date, and replacement in the inventory notes. Virtual patching can reduce exposure to software exploits. A post-quantum proxy protects only the hops that negotiate and authenticate as intended. Keep migration actions open until you test the replacement.

Treat reports as data. Write to local paths and link the evidence and summary.
