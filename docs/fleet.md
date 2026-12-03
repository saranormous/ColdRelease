# Set up recovery machines

Deliver the verifier and kit ahead of time using a trusted controller, machine image, or physical handoff. Authenticate both independently. A shared registry or mirror carries the signed release files.

## Use a shell or your existing management tool

The setup script needs Linux, a POSIX shell, GNU coreutils, and `flock` from util-linux. Make the mirrors available as local imports, mounts, or removable media. Enroll each machine under the account that will verify releases. Use an absolute deployment path on trusted storage for private state.

```sh
sudo ./fleet/setup-node.sh --enroll /var/lib/coldrelease ./coldrelease /trusted/kit \
  /mnt/recovery-primary /mnt/recovery-alternate
```

Run that from your management tool, a first-boot script, or by hand. You can put the approved verifier and kit in a base image, then enroll each machine to create its own checkpoint. For an enrolled machine, rerun setup without `--enroll` to change the verifier or mirror list. The new verifier checks the saved state before setup replaces files.

During recovery, pass the minimum release number from the incident lead to `verify`.

```sh
sudo /var/lib/coldrelease/verify --minimum-sequence 42
```

The command tries the configured mirrors and reports the checked image. If an enrolled machine loses its state, restore trust before re-enrolling. [Recovery runbook](recovery.md)

## Use Ansible

1. Use the Linux package or `make build`. Confirm the verifier’s provenance and architecture, then prepare the kit. [Publisher guide](publisher.md)
2. Copy `fleet/inventory.example.yml` to `inventory.yml`. List the machines you intend to provision. Set `coldrelease_binary` and `coldrelease_kit` to paths on the controller. List local import or mount paths in `coldrelease_repositories` in fallback order.
3. Enroll new hosts while the management channel is trusted.

```sh
ansible-playbook -i inventory.yml fleet/provision.yml --limit new-recovery-hosts \
  -e coldrelease_enroll=true
```

Replace `new-recovery-hosts` with your group or host pattern. For routine maintenance, omit `coldrelease_enroll=true`. The playbook checks saved state and stops on an enrolled host if state is missing. Use the recovery runbook after a known rebuild or disk restore, even if the files look valid.

The default directory is `/var/lib/coldrelease`. Provision from the account that will verify, usually root. Each host keeps its own root and checkpoint. Use a separate deployment directory and kit for each product.

### Verify across the Ansible fleet

Copy the bundle to the configured directories. Run the playbook while the management channel is trusted.

```sh
ansible-playbook -i inventory.yml fleet/verify.yml -e coldrelease_minimum_sequence=42
```

Ansible shows each machine’s receipt or error. Use the image path from the successful receipt in your installer. If SSH or the controller is down or suspect, run the preinstalled `verify` command locally. It can read signed files offline from site mirrors, a registry export, or removable media.

## Test the automation

Run `make check-node` for shell setup or `make check-fleet` with Python 3 and Ansible Core for the playbooks. Both exercise two host profiles, independent state, mirror fallback, setup reruns, and refusal after state loss. Try real enrollment with your own management access, mounts, and trust kit handoff.
