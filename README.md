# nb

`nb` is a command-line tool for managing a [NetBird](https://netbird.io) network:
peers, groups, access policies, routes, networks, DNS, users and setup keys.
It is built so that an AI agent can run it safely: every change is planned
first, checked against the live state, and confirmed by reading it back.

`nb` is not affiliated with NetBird GmbH.

## Why it exists

NetBird's own `netbird` command runs the client on one machine: `netbird up`,
`netbird status`. Managing the network itself (who is in which group, which
policy lets what through) happens in the dashboard or the REST API. `nb` puts
that management API on the command line, with:

- **planned changes.** Nothing is changed by accident. You (or an agent)
  write a plan, review its impact, and apply it. If someone changed the
  resource in the meantime, nothing is sent.
- **explanations.** `nb analyze access <peer>` shows which peers a peer can
  reach and be reached by, per policy, port and direction.
- **stable JSON.** `--json` on every command, versioned schemas, and exit
  codes that say whether a change happened.

It works with self-hosted NetBird and NetBird Cloud. It is tested against
self-hosted NetBird 0.77 through 0.85.

## Install

Homebrew (macOS and Linux):

```sh
brew install ardasevinc/tap/nb
```

Or download an archive for macOS or Linux (amd64, arm64) from the
[releases page](https://github.com/ardasevinc/netbird-cli/releases), check
it and put `nb` on your `PATH`:

```sh
sha256sum --check --ignore-missing checksums.txt   # macOS: shasum -a 256 -c --ignore-missing checksums.txt
tar -xzf nb_*_linux_amd64.tar.gz nb
```

Or build it with Go 1.26 or newer:

```sh
go install github.com/ardasevinc/netbird-cli/cmd/nb@latest
```

Release archives are signed with Sigstore; see
[docs/releases.md](docs/releases.md) to verify a signature.

## Five-minute start

You need a NetBird server and a personal access token (create one for your
user, or for a service user, under Team in the NetBird dashboard). The output below comes from a test
server with four made-up peers.

Add a profile. `nb` checks the token, finds your account and pins the
server, so plans made with this profile can only be applied there. The token
stays in your environment or a file; it is never written to the profile.

```console
$ export NETBIRD_TOKEN=nbp_...
$ nb profile add default --url https://netbird.example.com --token-ref env:NETBIRD_TOKEN
added profile default to ~/.config/nb/config.toml
server: https://netbird.example.com
account: dcets5h1151000c4a99g
```

Look around:

```console
$ nb peers list
dcett191151000c4aa3g	db-1	100.93.39.42	connected=false
dcett191151000c4aa80	web-1	100.93.59.115	connected=false
dcett191151000c4a9v0	web-2	100.93.11.118	connected=false
dcett191151000c4aacg	laptop-1	100.93.87.79	connected=false

$ nb groups list
dcets5h1151000c4a9ag	All	peers=4	resources=0
dcett111151000c4a9k0	web servers	peers=2	resources=0
dcett111151000c4a9lg	db	peers=1	resources=0

$ nb analyze access dcett191151000c4aa80
web-1 (dcett191151000c4aa80): 3 peers in its network map

web-2 (dcett191151000c4a9v0)
  can reach:      all (policy "Default")
  reachable from: all (policy "Default")

db-1 (dcett191151000c4aa3g)
  can reach:      all (policy "Default")
  reachable from: all (policy "Default")

laptop-1 (dcett191151000c4aacg)
  can reach:      all (policy "Default")
  reachable from: all (policy "Default")

This shows configured policy, not observed traffic.
```

Plan a change: let the web servers reach Postgres on the database group.

```console
$ nb stage create --from-json <<'EOF'
{"operation": "policies.create",
 "request": {"name": "web to db", "enabled": true,
   "rules": [{"name": "postgres", "enabled": true, "action": "accept",
     "protocol": "tcp", "bidirectional": false, "ports": ["5432"],
     "sources": ["dcett111151000c4a9k0"], "destinations": ["dcett111151000c4a9lg"]}]}}
EOF
planned policies.create: c55e56d58e131f9920e9800ff3b04d33@1
before: read from the server now
intended_after: derived from the request
impact: potentially changed (policy_create)
findings:
  blocking impact.policy_create: creating the policy may add reachability and requires exact acknowledgement
review: nb stage show c55e56d58e131f9920e9800ff3b04d33@1
apply:  nb apply c55e56d58e131f9920e9800ff3b04d33@1 --ack impact.policy_create
```

Apply it. A blocking finding must be acknowledged by name:

```console
$ nb apply c55e56d58e131f9920e9800ff3b04d33@1
not sent: blocking findings need acknowledgement; review them with nb stage show, then pass --ack impact.policy_create (or --ack-all-blocking)

$ nb apply c55e56d58e131f9920e9800ff3b04d33@1 --ack impact.policy_create
applied c55e56d58e131f9920e9800ff3b04d33@1
state: confirmed_success
reason: created resource matches intended state
resource: dceuec91151000c4b3t0
```

To undo it, plan the delete the same way:

```sh
echo '{"operation":"policies.delete","request":{"id":"dceuec91151000c4b3t0"}}' | nb stage create --from-json
```

## How planned changes work

A plan records four things: the operation, the request to send, the
resource's current state (`before`), and the state it must have afterwards
(`intended_after`). `nb stage create` reads `before` from the server and
derives `intended_after` from the request, unless you give them.

`nb apply` then:

1. refuses if the plan has unacknowledged blocking findings, such as a
   change that can open or close access;
2. reads the resource again and refuses if it no longer matches `before`,
   so a plan never overwrites someone else's change;
3. records the attempt locally before sending anything, then sends exactly
   one request, with no automatic retries;
4. reads the result back and checks it against `intended_after`.

The exit code tells you what happened: `0` applied and confirmed, `4`
rejected by NetBird with nothing changed, `5` sent but not confirmed (read
the resource before retrying), `6` not sent because of a safety check. Full
details are in [docs/changes.md](docs/changes.md).

Secrets never go into a plan. Fields like a client secret are given as
references (`client_secret_ref: "env:IDP_SECRET"`) and read only at apply.
One-time values that NetBird returns, such as a new setup key, are printed
once and not stored.

## Using it with an agent

`nb` ships its own guide for agents, matching the installed version:

```sh
nb skills get core
```

Point your agent at it, or copy [skills/core/SKILL.md](skills/core/SKILL.md)
into its skills folder. Give the agent a profile with `--read-only` if it
should only look and plan; `apply` is then refused before anything is sent.

Every command takes `--json` (one document) or `--jsonl` (one line per item,
ending with a `complete` or `error` line). `nb schema list` and
`nb schema show <id>` print the JSON schemas.

## More

- [docs/changes.md](docs/changes.md): plan format, examples per resource,
  findings, exit codes
- [docs/configuration.md](docs/configuration.md): profiles, tokens,
  environment variables, files
- [docs/json.md](docs/json.md): JSON and JSONL output, errors, schemas
- [docs/access-analysis.md](docs/access-analysis.md): what `analyze access`
  can and cannot tell you
- [docs/releases.md](docs/releases.md): verifying downloads
- [docs/development.md](docs/development.md): building, tests, releasing
- [CHANGELOG.md](CHANGELOG.md), [CONTRIBUTING.md](CONTRIBUTING.md),
  [SECURITY.md](SECURITY.md)

Licensed under the [Apache License 2.0](LICENSE).
