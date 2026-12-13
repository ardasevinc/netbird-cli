# Configuration

## Profiles

A profile names one NetBird server, the account on it, and where to read the
API token. `nb profile add` creates one after checking the token:

```sh
nb profile add default --url https://netbird.example.com --token-ref env:NETBIRD_TOKEN
nb profile add prod --url https://netbird.example.com --token-ref file:$HOME/.config/nb/prod.token --read-only
```

Use another profile with `--profile prod` or `NB_PROFILE=prod`. Without
either, `nb` uses the profile named `default`.

Profiles live in a TOML file:

```toml
[profiles.default]
url = "https://netbird.example.com"
server_identity = "https://netbird.example.com"
account_id = "cr8dmu9c1a2b3c4d5e6f"
credential_ref = "env:NETBIRD_TOKEN"
# optional
timeout = "30s"
ca_file = "/etc/ssl/private-ca.pem"
read_only = true
```

| Key | Meaning |
| --- | --- |
| `url` | Server address. Must be `https`, except for `localhost`/`127.0.0.1`. |
| `server_identity` | The server a plan is pinned to; `nb profile add` sets it to the URL's origin. Plans made with one server can never be applied to another. |
| `account_id` | The account plans are pinned to; `nb profile add` finds it. Needed if the token sees more than one account. |
| `credential_ref` | Where the token is: `env:NAME` or `file:/path`. The file must not be readable by other users. |
| `timeout` | Time limit per request, `1s` to `5m`. Default `20s`. |
| `ca_file` | Extra PEM certificate for a server with a private CA. |
| `read_only` | `true` allows reads and plans and refuses `apply` before anything is sent. Good for agents that should only propose changes. |

Reads work with only `url` and `credential_ref`. Planning and applying need
`server_identity` and `account_id`; `nb profile validate` says whether a
profile can apply.

The server and account can only come from the file. There is deliberately
no `NB_URL` or similar, so a stray environment variable can never send a
plan somewhere else.

## Files and environment

| What | Flag | Environment | Default |
| --- | --- | --- | --- |
| Profile file | `--config` | `NB_CONFIG` | `$XDG_CONFIG_HOME/nb/config.toml`, else `~/.config/nb/config.toml` |
| Plans and receipts | `--state` | `NB_STATE` | `$XDG_STATE_HOME/nb/ledger.db`, else `~/.local/state/nb/ledger.db` |
| Profile | `--profile` | `NB_PROFILE` | `default` |
| Request time limit | `--timeout` | `NB_TIMEOUT` | profile `timeout`, else `20s` |
| Diagnostics | `--log-level` | `NB_LOG_LEVEL` | `error` |

Flags win over environment variables, which win over the file.

`--log-level debug` writes each request's method, path, status and duration
to stderr. It never writes tokens, headers or bodies.

## A new self-hosted server

For a fresh self-hosted server that still shows its setup page, `nb setup
bootstrap` creates the first administrator and, if asked, a token:

```sh
nb setup bootstrap --url https://netbird.example.com --email admin@example.com \
  --name Admin --password-ref env:NB_ADMIN_PASSWORD --create-pat --pat-expire-in 30
```

The token is printed once. The server must allow it
(`NB_SETUP_PAT_ENABLED=true` on the management server).
