---
name: nb-core
description: Inspect and change a NetBird network with the nb CLI. Use when asked about NetBird peers, groups, access policies, routes, networks, DNS, users or setup keys, or to explain who can reach what.
---

# nb

`nb` manages a NetBird network through its management API. Reads are direct.
Every change is a plan that you create, review and then apply.

This guide matches the installed binary: `nb skills get core`.

## Rules

- Always pass `--json` (or `--jsonl` for long lists) and read `schema`, `ok`,
  the exit code and `error.code`. Human output is not stable.
- Never change NetBird another way (curl, the dashboard API) when nb can do
  it. Plans are what make a change checkable.
- Apply only what the person you work for has asked for or allowed. Show
  them the plan's findings first unless they said you may apply on your own.
- After exit 5, do not retry. Read the resource and report what you see.
- Never put a secret in a plan. Use the `*_ref` fields (`env:NAME` or
  `file:/path`). Treat `one_time_secret` in an apply result as a secret.

## Orient

```sh
nb --json profile list            # which profiles exist
nb --json profile validate        # can the selected profile apply?
nb --json capabilities            # server version, account, token user
```

Select a profile with `--profile <name>`. A profile with `read_only = true`
can read and plan but not apply.

## Read

```sh
nb --json peers list [--name <name>] [--ip <ip>]
nb --json groups list
nb --json policies list
nb --json routes list
nb --json networks list
nb --json networks resources list <network-id>
nb --json dns zones list
nb --json dns zones records list <zone-id>
nb --json dns nameservers list
nb --json users list
nb --json setup-keys list
nb --json events                      # audit log
nb --json analyze access <peer-id>    # who this peer can reach and be reached by
```

`analyze access` lists, per peer in the network map, the policy rules for
each direction with protocol and ports. It is configured policy, not proof
that packets flow.

Anything else: `nb --json coverage` lists every operation id;
`nb --json api get <operation-id> [path values]` returns its raw JSON.

## Change

1. Write a plan and pipe it to `nb --json stage create --from-json`:

   ```json
   {"operation": "groups.update",
    "request": {"id": "<group-id>", "name": "web servers", "peers": ["<peer-id>"]}}
   ```

   - `request` is the body NetBird receives. Updates are full objects: send
     every field the resource should keep. `nb stage preimage
     <read-operation> <id>` prints the current object.
   - Updates and deletes name the target in `id`. Nested resources also name
     the parent: `zone_id` (DNS records), `network_id` (network resources and
     routers), `user_id` (tokens).
   - Leave out `before`: nb reads it. Leave out `intended_after` for groups,
     policies, routes, peers, networks, DNS, posture checks, setup keys and
     users: nb derives it. Other operations need it.

2. Read the result: `data.findings` and `data.impact`. Blocking findings
   mean the change can affect access, routing, DNS or credentials. Report
   them to the person unless you are allowed to proceed.

3. Apply with the command in `data.apply_command`, which acknowledges each
   blocking finding by name:

   ```sh
   nb --json apply <stage-id>@1 --ack <finding-code>
   ```

4. Check `data.state`: `confirmed_success` or `already_satisfied`. A create
   returns `data.resource_id`.

Delete: `{"operation": "policies.delete", "request": {"id": "<policy-id>"}}`.
Plan the reverse change to undo something.

## Exit codes

| Exit | Meaning | Do |
| --- | --- | --- |
| 0 | done (or already in the intended state) | continue |
| 2 | bad input | fix the plan or arguments |
| 3 | nothing sent: config, token, network or read failure | fix and retry |
| 4 | NetBird rejected it; nothing changed; message has the reason | fix the request, make a new plan |
| 5 | sent, not confirmed | read the resource, do not retry, report |
| 6 | nothing sent: state changed since planning, finding not acknowledged, read-only profile | review, make a new plan |
| 7 | applied, but a one-time secret or local record was lost | report; the secret may need rotating |

`nb --json stage list` shows recent plans and their last result;
`nb --json stage show <ref>` shows one in full.
