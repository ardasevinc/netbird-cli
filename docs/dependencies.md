# Dependencies

nb keeps its dependencies few and prefers the Go standard library for HTTP,
TLS, JSON and hashing.

| Module | Use |
| --- | --- |
| `github.com/spf13/cobra` | command parsing |
| `github.com/pelletier/go-toml/v2` | profile file |
| `modernc.org/sqlite` | local plan store, pure Go so builds need no C compiler |

nb does not import NetBird's code. `tools/check-licenses.sh` checks the
licences of every module in the build.
