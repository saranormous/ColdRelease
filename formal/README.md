# Incident verification model

## Rules

1. Accept a release at or above the kit minimum, incident minimum if set, and last verified sequence. At the same sequence, require the saved digest.
2. Try mirrors in order under one lock. A rejected mirror permits the next attempt. A local clock, state, or write failure stops the run.
3. Save authenticated root updates even if a mirror fails later. The next mirror uses the newest trusted root.
4. Check metadata, manifest identity, image bytes, and freshness. Save the checkpoint before publishing the image or emitting a receipt. If a later step fails, the same verified release can be retried.

## Reproduce the check

Run the model with Java and the TLC jar from the official TLA+ release.

```sh
make check-model TLC_JAR=/path/to/tla2tools.jar
```

TLC explores three release numbers, two roots, two abstract digests, and up to three mirror attempts per run. It checks that checkpoints never regress or bind a sequence to different bytes, that a receipt follows durable state and authenticated staging, and that attempts are bounded. Each run terminates under fair completion of abstract operations.

The model treats cryptography, hashing, TUF rules, filesystem durability, and trusted time as inputs or assumptions. Tests exercise the implementation with Go fixtures, an independent Python publisher, and an incomplete mirror that advances the root. Ansible has its own local drill.
