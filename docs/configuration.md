# Configuration

Settings resolve in this order (highest precedence first): **flags → environment
variables → config file → built-in defaults.**

| Setting  | Flag        | Env var        | Config key       | Default                         |
| -------- | ----------- | -------------- | ---------------- | ------------------------------- |
| Org      | `--org`     | `AZDO_ORG`     | `org`            | _required_                      |
| Refresh  | `--refresh` | `AZDO_REFRESH` | `refreshSeconds` | `60s`                           |
| Notify   | `--notify`  | `AZDO_NOTIFY`  | `notify`         | `true`                          |
| Debug    | `--debug`   | `AZDO_DEBUG`   | —                | `false`                         |
| Log file | `--log-file`| —              | —                | `<user cache>/azure-pr-viewer/debug.log` |

The optional config file is JSON at `~/.config/azure-pr-viewer/config.json`
(honoring `XDG_CONFIG_HOME`):

```json
{
  "org": "contoso",
  "refreshSeconds": 45,
  "notify": true
}
```

**Notifications** are best-effort and delta-based: they fire when a PR is newly
assigned to you or a new unresolved comment appears on one of your PRs, never on
the initial load. On macOS you may be prompted to allow notifications for your
terminal the first time.

**The tab title** uses the standard `OSC` escape sequence. It works in common
terminals out of the box; inside **tmux** you may need `set -g allow-rename on`.
Most terminals restore the previous title when you quit.
