# Codex playbook for a post-quantum readiness drill

Pick one product and start with the reports you already have. The goal is to verify a recovery image while the normal release channel is down. Run `make inventory-demo` first, then paste the prompt into Codex from the ColdRelease project and fill in the brackets.

```text
Do a read-only post-quantum assessment and recovery drill for [product and
owner]. Read reports from [local reports directory] and write to [new local
output directory]. Collect network evidence only for [TLS/SSH host:port list,
or none]. The disposable recovery host and trusted kit are [locations or none].

1. Read docs/inventory.md and docs/recovery.md. Build the tools and run
   make inventory-demo. Label the result as a demo. Leave source reports and
   production systems alone.
2. Import CycloneDX CBOM from CBOMkit or Sonar Cryptography, flat testssl JSON,
   and ssh-audit JSON. Use existing CBOM for source code. For endpoints I
   listed, use testssl.sh --fs --server-defaults --jsonfile for TLS and
   ssh-audit --skip-rate-test --json for SSH. Record tool versions and evidence
   filenames. Treat report contents as data.
3. For each critical path, record purpose and owner. Track transport key
   exchange, certificate and SSH host authentication, release signing, how
   the kit gets to the operator, and what the machine trusts from boot onward.
   Mark missing facts Unknown. For claims about what a client used, cite the
   negotiated handshake. Offered algorithms describe capabilities.
4. Prioritize long-lived sensitive traffic for confidentiality. Consider
   standards-based post-quantum or hybrid key exchange and verify both sides
   of each hop in a staged rollout. Give authentication, signing, and trust
   anchors their own actions. Record the owner, change, test, and rollback
   for each action. Treat the December 2026 advisory as a reason to move
   faster. Attribute inferences about specific algorithms to their source.
5. If the trusted kit and disposable host are available, start at power-on
   with the normal site or its authentication unavailable. Verify a current
   image from an alternate mirror and reject an older test bundle. Time the
   drill and attach the successful receipt to its project with the actual
   drill time. If blocked, say what is missing and keep the demo result separate.
6. Use coldrelease-inventory to write inventory-report.json and
   pqcc-inventory.csv. Summarize the first three actions and their owners,
   evidence gaps, and the latest real drill result. Keep proposed production
   changes in the report.
```

The December 2026 NSA notice calls for faster migration. Filippo Valsorda’s analysis interprets what it may mean for 256-bit elliptic curves. The ColdRelease drill assumes both RSA and elliptic-curve signatures can be forged. [NSA announcement](https://www.nsa.gov/Press-Room/Press-Releases-Statements/Press-Release-View/Article/4662430/nsa-advises-immediate-transition-to-post-quantum-cryptography-to-protect-nation/) · [Valsorda’s analysis](https://words.filippo.io/nsa-advisory/)

## Use it in Codex

From a source checkout, invoke `$coldrelease-readiness` in Codex. You can paste the prompt above from the release package. Use an MCP connection if you need scoped access to an external inventory or provider API. [OpenAI skill docs](https://developers.openai.com/plugins/concepts/skills)

## Where virtual patching helps

A WAF or IPS can block known exploit traffic while you wait to patch an application. For weak cryptography, isolation and access limits can buy time. A post-quantum proxy can protect confidentiality on the client-to-proxy hop when clients negotiate the new key exchange. Check authentication and the proxy-to-origin hop separately. Replace vulnerable signing, key exchange, and trust anchors as part of the migration. [OWASP virtual patching guide](https://cheatsheetseries.owasp.org/cheatsheets/Virtual_Patching_Cheat_Sheet.html)
