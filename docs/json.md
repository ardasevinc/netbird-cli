# JSON output

`--json` prints exactly one JSON document on stdout; `--jsonl` prints one
line per item. Human-readable output is the default even when stdout is not
a terminal, so scripts and agents should always pass one of the two flags.
Diagnostics go to stderr.

## Results

```json
{"schema": "nb/v1/groups-list-result", "ok": true, "operation": "groups.list",
 "data": {"groups": [...], "completeness": {"state": "complete", "reason": null}}}
```

- `schema` names the JSON schema of the document. `nb schema list` lists all
  of them and `nb schema show <id>` prints one; they are also in
  [`schemas/`](../schemas).
- `completeness.state` is `complete` when the list holds everything the
  server has, `partial` when it is one page (`nb events network-traffic`
  and `nb events proxy` page on the server), and `unknown` for raw reads.

Schemas under `nb/v1` only grow: fields may be added, but are not removed or
changed in meaning. A breaking change would get `nb/v2`.

`nb api get <operation-id> [path values] [--query k=v]` returns any read
operation nb knows as raw server JSON, for fields nb does not normalize.

## Errors

A failing command exits non-zero and, with `--json`, prints:

```json
{"schema": "nb/v1/error", "ok": false, "operation": "cli",
 "error": {"code": "rejected", "class": "remote",
           "message": "policies.create did not produce a confirmed success: ...",
           "details": {"stage_id": "...", "revision": 1, "state": "definitively_rejected",
                       "attempt_id": "...", "dispatched": true}}}
```

| Exit | `code` | `class` | Meaning |
| --- | --- | --- | --- |
| 1 | `internal` | `internal` | A bug in nb. |
| 2 | `invalid_input` | `input` | Bad arguments or plan. |
| 3 | `not_dispatched` | `precondition` | Config, token, network or read failure; no change was sent. |
| 4 | `rejected` | `remote` | NetBird rejected the change; nothing changed. |
| 5 | `uncertain` | `outcome` | A change was sent but not confirmed. Read before retrying. |
| 6 | `safety_conflict` | `conflict` | A safety check refused; no change was sent. |
| 7 | `receipt_failed` | `outcome` | Applied, but a one-time value or the local record was lost. |

`details` appears on `apply` failures. `message` is for people and may
change wording; match on `code`, the exit code and `details.state`.

When NetBird rejects a request, the message includes the short reason from
NetBird's response (at most 200 characters, one line). No other part of a
server response, and no token or secret, appears in errors.

## JSONL

```console
$ nb --jsonl groups list
{"schema":"nb/v1/stream-event","type":"record","operation":"groups.list","data":{"id":"...","name":"All",...}}
{"schema":"nb/v1/stream-event","type":"complete","operation":"groups.list","data":{"count":1,"completeness":{"state":"complete","reason":null}}}
```

Every stream ends with exactly one `complete` or `error` line. A stream that
ends without one was cut off and must not be read as an empty result.
