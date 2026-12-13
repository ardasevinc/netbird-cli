# Security

Report a vulnerability privately through GitHub:
[Report a vulnerability](https://github.com/ardasevinc/netbird-cli/security/advisories/new).
Please do not open a public issue for it.

Expect a first answer within a week. Fixes ship as a new release; the
changelog and the advisory name the affected versions.

When you report anything, public or private, leave out tokens, setup keys,
your server's address and names from your network. A made-up example is
enough.

## What nb protects

- Tokens are read from an environment variable or a file readable only by
  you, and sent only to the profile's server.
- Secrets in plans are references (`env:` or `file:`), resolved at apply and
  never stored. One-time values NetBird returns are printed once and not
  stored.
- Errors and debug logs never contain tokens, headers, request bodies or
  response bodies, except NetBird's short error message.
- A plan is pinned to one server and account and refuses to apply if the
  resource changed since it was made.

nb does not replace NetBird's own access control: it can only do what the
token's user may do.
