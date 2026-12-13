# Verifying a release

Each release on the
[releases page](https://github.com/ardasevinc/netbird-cli/releases) has:

- `nb_<version>_<os>_<arch>.tar.gz` for macOS and Linux, amd64 and arm64,
  each with the binary, `LICENSE`, `NOTICE` and `README.md`;
- `checksums.txt` with the SHA-256 of every archive;
- `<file>.sigstore.json`: a keyless Sigstore signature made by the release
  workflow, for every archive and for `checksums.txt`;
- `<archive>.sbom.json`: a software bill of materials (SPDX).

Check an archive:

```sh
version=1.3.0
sha256sum --check --ignore-missing checksums.txt
cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity "https://github.com/ardasevinc/netbird-cli/.github/workflows/release.yml@refs/tags/v$version" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
```

A valid signature proves the file was built by this repository's release
workflow for that tag. `nb version` prints the version and commit it was
built from.

Homebrew installs the same archives through the
[`ardasevinc/tap`](https://github.com/ardasevinc/homebrew-tap) formula,
which pins each archive's SHA-256.
