# Prepare a GitHub prerelease

Build both Linux packages from the same source and Go toolchain. Set `tag` to match the source you’re releasing. The examples use `v0.1.0-rc.2`. To reproduce an existing archive, build from that release’s source tag.

```sh
tag=v0.1.0-rc.2
make check check-publisher
make package ARCH=amd64 RELEASE_VERSION="$tag"
make package ARCH=arm64 RELEASE_VERSION="$tag"
make provider-starter
```

Check the archive hashes and compare a clean rebuild. Unpack each package, run the demo on its architecture or an emulator, and confirm `coldrelease version` matches the tag. Distribute the hashes with the archives. Operators still need to authenticate the verifier through a trusted handoff.

Choose the repository, assign someone to watch security reports, and enable private reporting. Use the test workflow to check the reviewed commit, then tag and push it. Draft the release once the tag is on the remote. [GitHub private reporting](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/configure-vulnerability-reporting/configure-for-a-repository)

```sh
repo=OWNER/REPO
tag=v0.1.0-rc.2
gh release create "$tag" --repo "$repo" --verify-tag --draft --prerelease \
  --title "ColdRelease $tag" --notes-file RELEASE-NOTES.md \
  "dist/coldrelease-$tag-linux-amd64.tar.gz" \
  "dist/coldrelease-$tag-linux-amd64.tar.gz.sha256" \
  "dist/coldrelease-$tag-linux-arm64.tar.gz" \
  "dist/coldrelease-$tag-linux-arm64.tar.gz.sha256" \
  "dist/coldrelease-provider-starter.tar.gz" \
  "dist/coldrelease-provider-starter.tar.gz.sha256"
```

Review the draft before publishing and inviting testers. Use the CLI, publisher test, and operator drill for routine releases. Refer to the model when changing the recovery rules. [Pilot invitation](launch.md) · [Recovery model](../formal/README.md)
