# Development

Requires Go (the version in `go.mod` or newer) and
[`just`](https://github.com/casey/just).

```sh
just build          # bin/nb
just test           # unit tests
just gate           # everything CI runs
```

`just gate` runs formatting (gofumpt), tests, race tests, vet, staticcheck,
golangci-lint, gosec, govulncheck, module and licence checks, the generated
schema and coverage checks, and cross-builds for macOS and Linux. The
analysis tools are pinned in `.github/workflows/ci.yml`.

## Against a real server

`just e2e-selfhosted` starts a throwaway NetBird server and two clients in
Docker, creates an admin with `nb setup bootstrap`, and exercises reads,
access analysis and planned changes end to end. It removes the containers
when done and never touches a configured profile.

```sh
NB_E2E_NETBIRD_VERSION=0.85.1 just e2e-selfhosted
```

## Layout

| Path | What |
| --- | --- |
| `cmd/nb` | entry point |
| `internal/cli` | commands and output |
| `internal/netbird` | management API client |
| `internal/mutationengine` | apply: preimage checks, dispatch, read-back |
| `internal/mutation` | comparison and safety rules |
| `internal/analysis` | impact findings and access analysis |
| `internal/ledger` | local SQLite store for plans and attempts |
| `internal/catalog/assets` | JSON schemas, agent skills and the coverage manifest built into the binary; `schemas/` and `skills/` are checked copies |
| `coverage/` | the API operations nb covers, reconciled against NetBird's OpenAPI |

## Releasing

1. Update `CHANGELOG.md`.
2. Tag `vX.Y.Z` on `main` and push the tag.
3. The release workflow runs GoReleaser: archives, checksums, SBOMs,
   Sigstore signatures, the GitHub release, then the Homebrew formula in
   `ardasevinc/homebrew-tap` (needs the `HOMEBREW_TAP_TOKEN` secret).
