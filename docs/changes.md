# Planned changes

Every change to NetBird goes through two commands:

```sh
nb stage create --from-json < plan.json   # record the plan locally, send nothing
nb apply <stage-id>@1 [--ack <code>...]   # send it and confirm the result
```

## The plan

A plan is one JSON object on stdin:

| Field | Required | Meaning |
| --- | --- | --- |
| `operation` | yes | What to do, for example `groups.create` or `policies.update`. `nb coverage` lists every operation; the ones that change something have a method other than `GET`. |
| `request` | yes | The JSON body NetBird receives. Updates and deletes name their target in `id`. Nested resources also name their parent: `zone_id` for DNS records, `network_id` for network resources and routers, `user_id` for tokens, `peer_id` for ingress ports. These are used in the URL and removed from the body. |
| `before` | no | The resource as the server returns it now. Left out, `nb` reads it with the same request `apply` repeats later. Use `null` for a singleton that does not exist yet. |
| `intended_after` | no | What the resource must contain afterwards. Left out, `nb` derives it: the request for a create, `before` with the request applied for an update, `{}` for a delete. Integrations, billing, MSP and invite flows need it explicitly. |
| `findings` | no | Extra findings to record with the plan. |

Updates use NetBird's full-object `PUT` semantics: send every field the
resource should keep, not only the one that changes. `nb stage preimage
<read-operation> <id>` prints the current object to start from.

`nb` prints the plan's id, impact and findings. `nb stage show <ref>` prints
everything it recorded; `nb stage list` lists recent plans; `nb stage cancel
<ref>` makes a plan unusable.

## Examples

Group IDs, peer IDs and so on come from the list commands (`nb groups list`,
`nb peers list`, ...).

Create a group, then put a peer in it:

```json
{"operation": "groups.create", "request": {"name": "web servers"}}
```

```json
{"operation": "groups.update",
 "request": {"id": "<group-id>", "name": "web servers", "peers": ["<peer-id>", "<peer-id>"]}}
```

Rename a peer:

```json
{"operation": "peers.update",
 "request": {"id": "<peer-id>", "name": "web-1", "ssh_enabled": false,
             "login_expiration_enabled": false, "inactivity_expiration_enabled": false}}
```

Allow one group to reach another on one port:

```json
{"operation": "policies.create",
 "request": {"name": "web to db", "enabled": true,
   "rules": [{"name": "postgres", "enabled": true, "action": "accept", "protocol": "tcp",
              "bidirectional": false, "ports": ["5432"],
              "sources": ["<web-group-id>"], "destinations": ["<db-group-id>"]}]}}
```

Route a subnet through a group of peers:

```json
{"operation": "routes.create",
 "request": {"description": "office lan", "network_id": "office", "network": "10.10.0.0/24",
             "peer_groups": ["<router-group-id>"], "groups": ["<all-group-id>"],
             "enabled": true, "masquerade": true, "metric": 9999, "keep_route": false}}
```

A private DNS zone with one record:

```json
{"operation": "dns.zones.create",
 "request": {"name": "corp", "domain": "corp.internal", "enabled": true,
             "enable_search_domain": false, "distribution_groups": ["<all-group-id>"]}}
```

```json
{"operation": "dns.records.create",
 "request": {"zone_id": "<zone-id>", "name": "db.corp.internal", "type": "A",
             "content": "100.64.0.20", "ttl": 300}}
```

A reusable setup key for new laptops (the key is printed once by `apply`):

```json
{"operation": "setup_keys.create",
 "request": {"name": "new laptops", "type": "reusable", "expires_in": 86400,
             "auto_groups": ["<laptops-group-id>"], "usage_limit": 0}}
```

A service user and a token for it:

```json
{"operation": "users.create",
 "request": {"name": "deploy bot", "role": "user", "auto_groups": [], "is_service_user": true}}
```

```json
{"operation": "users.tokens.create",
 "request": {"user_id": "<user-id>", "name": "ci", "expires_in": 30}}
```

Delete anything by id:

```json
{"operation": "policies.delete", "request": {"id": "<policy-id>"}}
```

## Findings and acknowledgement

`nb stage create` computes the change's impact and attaches findings. A
**blocking** finding, such as `impact.policy_create` or
`impact.group_delete`, marks a change that can open or close access, alter
routing or DNS, or touch credentials. `apply` refuses until each one is
acknowledged by name with `--ack <code>`, or all at once with
`--ack-all-blocking`. Changes that cannot affect access, such as renaming a
group, have no blocking finding.

There is no approval step built in. Whether a person reviews a plan before
`--ack` is up to you or your agent's instructions.

## What apply checks

1. The profile must match the plan's profile, server and account.
2. Blocking findings must be acknowledged.
3. The resource is read again. It must still mean the same as `before`,
   ignoring fields NetBird changes on its own (last seen times, peer counts,
   client-reported peer details, setup-key usage). Otherwise nothing is sent.
   If the resource already matches `intended_after`, nothing is sent either
   and the result is `already_satisfied`.
4. The attempt is recorded locally, then one request is sent. `nb` never
   retries a request on its own.
5. The result is read back and must contain everything `intended_after`
   states. NetBird does not echo writes in the same shape, so this compares
   meaning: a group ID matches the group object returned for it, a missing
   field equals an empty one, and lists of IDs are compared as sets.

Running `apply` again on a plan that already succeeded does nothing and
reports `already_satisfied`.

## Results and exit codes

| Exit | State | Meaning | What to do |
| --- | --- | --- | --- |
| 0 | `confirmed_success` | Sent and confirmed by read-back. | Nothing. |
| 0 | `already_satisfied` | The resource was already in the intended state. | Nothing. |
| 2 | | Invalid input: bad plan, unknown operation, missing id. | Fix the plan. |
| 3 | `not_dispatched` | Not sent: config, token, network or read failure. | Fix the cause and retry. |
| 4 | `definitively_rejected` | Sent and rejected by NetBird; nothing changed. The message includes NetBird's reason. | Fix the request, make a new plan. |
| 5 | `partial` or `unknown` | Sent, but the result could not be confirmed. For a create the message names the new resource. | Read the resource before doing anything else. Do not retry blindly. |
| 6 | | Not sent: the live state changed since planning, a finding is not acknowledged, the plan was cancelled, or the profile is read-only. | Review, then make a new plan or acknowledge. |
| 7 | | Applied, but a one-time secret or the local record could not be delivered. | Check the resource; rotate the secret if it was lost. |

With `--json`, a failed apply returns an `nb/v1/error` document whose
`error.details` carries `state`, `dispatched` and, for a create, `resource_id`.

## Secrets

Fields that carry a secret are never stored in a plan. Give a reference
instead, resolved only when the request is sent:

| Operation | Reference fields |
| --- | --- |
| `identity_providers.*`, `azure_idp.*` | `client_secret_ref` |
| `google_idp.*` | `service_account_key_ref` |
| `edr.intune.*`, `edr.falcon.*` | `secret_ref` |
| `edr.sentinelone.*`, `edr.fleetdm.*` | `api_token_ref` |
| `edr.huntress.*` | `api_key_ref`, `api_secret_ref` |
| `event_streaming.*` | `config_ref` |
| `notification_channels.*` | `target_ref` |
| `reverse_proxy_services.*` | `auth_ref` |
| `agent_network.providers.*` | `api_key_ref` |
| `users.password.update` | `old_password_ref`, `new_password_ref` |
| `users.invites.accept` | `invite_token_ref`, `password_ref` |

A reference is `env:NAME` or `file:/path` (the file must be readable only by
you). A plan that contains the raw secret field is refused.

New setup keys, tokens, invite links and proxy tokens are returned once in
the `apply` result (`one_time_secret`) and stored nowhere.

## Local state

Plans and apply attempts are kept in a SQLite file (default
`~/.local/state/nb/ledger.db`, mode 0600). It holds requests and server
reads, which NetBird returns with secrets masked, but no tokens or resolved
secrets.
