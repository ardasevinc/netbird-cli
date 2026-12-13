# Changelog

## 1.3.0

Fixes for changes that NetBird applied but nb reported as failed, and a
much shorter path from install to first change.

### Fixed

- **Applied changes reported as unconfirmed (exit 5).** nb compared the
  server's read-back too literally, so an agent trusting the exit code could
  retry and create a duplicate. Affected: policies (NetBird returns group
  objects for group IDs and leaves out empty fields such as `port_ranges`),
  DNS records and other nested resources (`zone_id`, `network_id` are not
  echoed back), peer renames (NetBird rewrites `dns_label`), and setup-key
  revocation (derived `state` and `valid` change). nb now compares what the
  server means. A real mismatch names the created resource and the fields
  that differ, and says not to retry.
- **Plans drifting for no reason.** Fields NetBird changes on its own (last
  seen and login times, peer counts, client-reported peer details,
  setup-key usage) no longer count as a change to the resource.
- **`routes.create` always failed** with HTTP 422, because the route's
  `network_id` was stripped from the request.
- **Rejected requests did not say why.** Errors now include NetBird's own
  message, for example "only one of 'peer' or 'peer_groups' should be
  provided", and 401/403 errors say what to check.
- **JSON error codes were always `invalid_input`.** `error.code` and
  `error.class` now match the exit code. Apply failures add
  `error.details` with the state, whether the request was sent, and the
  created resource id. Scripts that matched `invalid_input` for every
  failure need to match the real codes; see [docs/json.md](docs/json.md).
- **`--jsonl` streamed some lists as a single record**: setup keys,
  nameserver groups, tokens, invites, posture checks, identity providers and
  network routers.
- **Output did not match its schemas.** Policies and accounts contain
  `null` where the schema demanded an array; the schemas now allow `null` for
  arrays NetBird may send as null. `stage preimage` used an undeclared
  schema, and `apply`, `profile show` and the error document emitted fields
  their schemas did not list.
- **Profiles that could not apply.** A profile without `server_identity`
  and `account_id` passed validation and accepted plans no profile could
  ever apply. `stage create` now refuses it and says how to fix it, and
  `profile validate` reports it.
- Running `apply` again on a plan that already succeeded reported drift. It
  now reports `already_satisfied` and sends nothing.
- `nb --version` failed with "unknown flag".
- Built with Go 1.26.12, which fixes four `net/http` vulnerabilities in Go
  1.26.10.

### Added

- `nb profile add` checks the token, finds the account and pins the server.
- `nb stage create` reads `before` itself and derives `intended_after` for
  groups, policies, routes, peers, networks, DNS, posture checks, setup keys
  and users. Existing plans with both fields work as before.
- `nb stage list` shows recent plans and their last result.
- `stage create`, `stage show` and `apply` print the impact, blocking
  findings and the exact apply command.
- `nb analyze access` prints protocol, ports and policy per direction.
- Plain-language help for every command, with examples for `stage create`,
  `apply` and `profile add`.

### Changed

- The README and docs were rewritten; reference material moved to `docs/`.
- The self-hosted end-to-end test runs against NetBird's published images
  for any version (`NB_E2E_NETBIRD_VERSION`) and covers 0.77, 0.84 and 0.85.

## Earlier versions

See the [GitHub releases](https://github.com/ardasevinc/netbird-cli/releases)
for 1.2.5 and before.
