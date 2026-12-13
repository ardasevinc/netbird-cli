# Contributing

Bug reports and pull requests are welcome.

**Reporting a bug.** Say which nb version (`nb version`) and NetBird version
(`nb capabilities`) you use, what you ran and what happened. Add `--json`
output if you have it. Replace names, addresses and IDs from your network
with made-up ones, and never paste a token or setup key.

**Changing code.**

- Run `just gate` before opening a pull request; CI runs the same checks.
  [docs/development.md](docs/development.md) explains them and how to test
  against a throwaway NetBird server.
- Add a test for a fixed bug when it protects against a real mistake.
- Keep `--json` output compatible: add fields, do not remove or rename
  them. Update the schema in `internal/catalog/assets/schemas` and copy it
  to `schemas/`.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org)
  (`fix:`, `feat:`, `docs:` ...).
- Never test against a network you depend on. Use a throwaway server.

By contributing you agree that your work is licensed under the
[Apache License 2.0](LICENSE).
