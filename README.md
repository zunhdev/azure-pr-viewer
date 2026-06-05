# Azure PR Viewer

A fast terminal dashboard for your Azure DevOps pull requests. It authenticates
through the Azure CLI (no PAT to manage), then shows — and periodically
refreshes — the three lists that drive your day:

- **Created by me** — the PRs you opened and are shepherding to merge.
- **Required from me** — PRs where you're a *required* reviewer (the ones that
  block the merge until you weigh in).
- **Optional for me** — PRs where you're only an *optional* reviewer.

Each row shows status, a **resolved / started** comment-thread ratio, age, and
(for your own PRs) a required-reviewer **approvals** tally, or (for reviews) the
author and your current vote — with one-key shortcuts to open the PR in a
browser or copy its link.

```
  Azure PR Viewer                                          next ↻ 42s ▰▰▰▰▰▰▱▱
 Alex Rivera @ contoso · updated 6s ago
 ▸ 3 awaiting your review · 1 of yours need attention

 Created by me (1)
 ╭────────────────────────────────────────────────────────────────────────────────────────────╮
 │   Status          PR      Title                       Approvals  Repo        Comments  Age │
 │ ❯ needs approval  !20992  Fix token refresh race      1/2        core-api    6/7       3d  │
 ╰────────────────────────────────────────────────────────────────────────────────────────────╯
 Required from me (2)
 ╭─────────────────────────────────────────────────────────────────────────────────╮
 │   My vote   PR      Title              Author        Repo        Comments  Age  │
 │   waiting   !20910  Bump dependencies  Priya Sharma  platform    9/12      1d   │
 │   rejected  !20961  Investigate flaky  Tomás Méndez  web-portal  ?         3h   │
 ╰─────────────────────────────────────────────────────────────────────────────────╯
 Optional for me (1)
 ╭─────────────────────────────────────────────────────────────────────────────────╮
 │   My vote   PR      Title              Author        Repo        Comments  Age  │
 │   approved  !20955  Tidy logging       Jia Chen      web-portal  4/4       6h   │
 ╰─────────────────────────────────────────────────────────────────────────────────╯
 tab switch list • enter/o open in browser • y copy URL • r refresh • ? help • q quit
```

> The focused panel's border is highlighted, the countdown bar animates toward
> the next refresh, comment ratios are colored (green = resolved, red = pending),
> and approved reviews are dimmed.

---

## Features

- **Azure CLI authentication** — uses your existing `az login` session; tokens
  are cached and refreshed automatically, so long-running sessions never expire
  mid-use.
- **Three focused lists** — created-by-me, reviews *required* of you, and reviews
  where you're *optional* — split by your reviewer role and deduplicated so your
  own PRs never appear under reviews.
- **Comment insight** — a `resolved/started` comment-thread ratio per PR (each
  discussion thread counts once, regardless of how many replies it holds),
  colored **green** when every thread is resolved and **red** while threads
  remain (`—` when there are none, `?` when the lookup failed). Fetched
  concurrently and tolerant of partial failures, so one PR's failed thread load
  never breaks the dashboard.
- **Merge-readiness at a glance** — for your own PRs the Status column reports
  what's actually blocking completion rather than a bare "active": **unresolved**
  (open comment threads), **needs approval** (required reviewers haven't all
  approved), **checks failing** (a blocking build/status policy was rejected),
  or **ready to merge** (approved, comments resolved, checks pass). It never
  claims "ready to merge" off a signal it couldn't fetch.
- **Approvals tally** — your own PRs also show an `approved/required` count of
  required reviewers, green once everyone's approved and amber while approvals
  are still outstanding (`—` when the PR has no required reviewers).
- **Review-oriented ordering** — *Created by me* is newest-first; the review
  lists are grouped by repository so you can clear one repo at a time, with
  already **approved** PRs dimmed since they no longer need you.
- **Actionable shortcuts** — open a PR in the browser or copy its URL without
  leaving the terminal.
- **Live refresh with a countdown** — auto-refreshes on an interval (default
  60s) with an animated bar counting down to the next sync and a spinner while
  it's running; `r` forces an immediate refresh.
- **At-a-glance summary** — a header line tells you how many reviews await you
  and how many of your PRs have unresolved threads (or "all caught up").
- **Desktop notifications** — cross-platform alerts (macOS / Linux / Windows)
  when a new PR is assigned to you for review or a new unresolved comment lands
  on one of your PRs. Delta-based, so you're only told about *changes* — never
  the whole list on startup. Disable with `--notify=false`.
- **Live tab title** — the terminal tab title updates with your counts
  (e.g. `PRs: 2 review · 1 attn`, or `Azure PR Viewer ✓` when clear).
- **Adaptive layout** — bordered panels that highlight the focused list, relative
  timestamps ("updated 6s ago"), and columns that gracefully drop on narrow
  terminals so nothing ever overflows.
- **Resilient UI** — a failed refresh keeps the last good data on screen and
  surfaces the error inline.

## Prerequisites

- **Go 1.26+** (only to build from source).
- **[Azure CLI](https://learn.microsoft.com/cli/azure/install-azure-cli)**
  (`az`) on your `PATH`.
- A signed-in Azure session with access to your Azure DevOps organization:

  ```sh
  az login
  ```

## Install

**Download a prebuilt binary** for your OS/arch from the
[Releases](https://github.com/zunhdev/azure-pr-viewer/releases) page and extract
the archive (`tar.gz` on macOS/Linux, `zip` on Windows). It contains a single
executable, `prviewer` (`prviewer.exe` on Windows) — put it somewhere on your
`PATH` so you can run `prviewer` from any directory:

- **macOS / Linux** — for a system-wide install drop it in `/usr/local/bin`
  (already on the default `PATH`), or for a user-only install use `~/.local/bin`:

  ```sh
  # system-wide (asks for your password)
  sudo install -m 0755 prviewer /usr/local/bin/prviewer

  # or, just for you (make sure ~/.local/bin is on your PATH)
  mkdir -p ~/.local/bin && install -m 0755 prviewer ~/.local/bin/prviewer
  ```

  `install` copies the file and sets the executable bit in one step. If you only
  `cp` it, run `chmod +x prviewer` so it can be launched.

- **Windows** — there's no standard `bin` directory, so create one and add it to
  your `PATH`. In PowerShell:

  ```powershell
  $dir = "$env:LOCALAPPDATA\Programs\prviewer"
  New-Item -ItemType Directory -Force -Path $dir | Out-Null
  Move-Item -Force .\prviewer.exe $dir
  # add it to your user PATH (one-time; open a new terminal afterwards)
  [Environment]::SetEnvironmentVariable(
    "Path", [Environment]::GetEnvironmentVariable("Path", "User") + ";$dir", "User")
  ```

  Then open a fresh terminal and run `prviewer`.

> The release binaries aren't code-signed yet, so the first launch may be
> blocked: on **macOS** Gatekeeper says the app "cannot be opened" —
> right-click → Open, or run `xattr -d com.apple.quarantine ./prviewer`; on
> **Windows** SmartScreen shows a warning — click *More info → Run anyway*.
> (Signing/notarization is planned.)

**With Go** (1.26+):

```sh
go install github.com/zunhdev/azure-pr-viewer/cmd/prviewer@latest
```

**Build from source:**

```sh
git clone https://github.com/zunhdev/azure-pr-viewer && cd azure-pr-viewer

# just run it (no install — compiles to a temp dir, ideal for a quick try):
go run ./cmd/prviewer --org contoso

# or build a binary into ./bin:
go build -o bin/prviewer ./cmd/prviewer   # produces ./bin/prviewer
# or, with mise (see Development): mise run build
# or install into your GOBIN:
go install ./cmd/prviewer
```

## Usage

```sh
prviewer --org contoso   # your Azure DevOps organization (required)
prviewer --refresh 30s   # faster auto-refresh
prviewer --notify=false  # silence desktop notifications
prviewer --debug         # write debug logs to a file (see --log-file)
```

The organization is required — pass it with `--org`, the `AZDO_ORG` environment
variable, or the config file (see [Configuration](#configuration)). Everything
else has a sensible default.

### Keybindings

| Key            | Action                          |
| -------------- | ------------------------------- |
| `↑` / `k`      | Move up                         |
| `↓` / `j`      | Move down                       |
| `tab` / `←` `→`| Switch between the two lists    |
| `enter` / `o`  | Open the selected PR in browser |
| `y` / `c`      | Copy the selected PR's URL      |
| `r`            | Refresh now                     |
| `?`            | Toggle full help                |
| `q` / `ctrl+c` | Quit                            |

## Configuration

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

## How it works

1. **Token.** `az account get-access-token --resource 499b84ac-1321-427f-aa17-267ca6975798`
   yields a Microsoft Entra token scoped to Azure DevOps. It's cached and
   re-acquired ~5 minutes before expiry.
2. **Identity.** `GET /{org}/_apis/connectionData` resolves your user GUID, used
   to filter PRs by creator and reviewer.
3. **Lists.** Two concurrent calls to the org-wide
   `GET /{org}/_apis/git/pullrequests` with `searchCriteria.creatorId` and
   `searchCriteria.reviewerId` (`status=active`). The reviewer list is then
   split by the `isRequired` flag on your reviewer entry into the *required* and
   *optional* sections. The same response carries every PR's reviewer votes, so
   the **approvals** tally (required reviewers who approved / total required) is
   computed from it directly — no extra request.
4. **Comments (the N+1).** The list endpoint doesn't return comment counts, so
   for each PR the app fetches `.../pullRequests/{id}/threads` — fanned out with
   bounded concurrency (8 at a time) and cancelled if a new refresh starts.
   Counting is at *thread* granularity, since Azure DevOps resolves threads, not
   individual comments — each started thread counts once no matter how many
   replies it holds.
   - **Started threads** = threads with at least one non-system, non-deleted
     comment (system lifecycle events and deleted threads are ignored).
   - **Unresolved threads** = started threads whose status is `active` or
     `pending` (resolved = `fixed` / `wontFix` / `closed` / `byDesign`).
5. **Checks (your PRs only).** To know whether a PR is *ready to merge*, the app
   reads its branch-policy evaluations
   (`GET /{project}/_apis/policy/evaluations?artifactId=…`) and looks only at the
   blocking **Build** and **Status** policies — the CI "checks", as opposed to
   the reviewer/comment governance policies tracked separately. This runs only
   for *Created by me* (where the Status column is shown) and degrades to "active"
   if it fails, never overclaiming readiness.
6. **Render.** A [Bubble Tea](https://github.com/charmbracelet/bubbletea) UI
   updates atomically on the main loop; all I/O happens in background commands,
   so the interface never blocks.

## Architecture

A small, layered design with one testable client seam:

```
cmd/prviewer/main.go        Entrypoint: flags → config → preflight auth → run TUI
internal/
  config/config.go          Settings resolution (flags > env > file > defaults)
  azure/
    token.go                Azure CLI token provider (cache + refresh)
    client.go               DevOps client; FetchDashboard concurrent fan-out
    types.go                API DTOs + domain types + pure thread-counting
    *_test.go               httptest-backed and table-driven tests
  tui/
    model.go                Bubble Tea model + Init
    update.go               Message/key handling
    view.go                 Layout, sorting & rendering
    prtable.go              Custom colorable table widget
    notify.go               Delta-based desktop notifications
    commands.go             Async commands + message types
    keys.go                 Key bindings (+ help)
    styles.go               Lip Gloss styles
```

- **`config`** owns all settings; nothing else reads the environment.
- **`azure`** is the only network layer. `Client.FetchDashboard` is the single
  high-level operation; it's exercised end-to-end via an `httptest` server.
- **`tui`** follows the Elm architecture (model / update / view). The model is
  mutated only on the UI goroutine; every network call is a `tea.Cmd` that
  returns a message.

## Development

The toolchain and dev tasks are managed by [mise](https://mise.jdx.dev)
(see `mise.toml`). After `mise install`:

```sh
mise tasks                    # list all tasks
mise run build                # compile into ./bin
mise run run -- --org contoso # build & run with flags
mise run test                 # go test ./...
mise run lint                 # golangci-lint run
mise run fmt                  # gofumpt -w .
mise run vuln                 # govulncheck ./...
mise run check                # fmt + vet + lint + test (run before committing)
mise run snapshot             # local GoReleaser build into ./dist (release dry-run)
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the full contributor workflow and how
releases are cut.

## Troubleshooting

- **"not signed in to the Azure CLI" / it asks you to `az login`** — run
  `az login` and ensure you can reach `https://dev.azure.com/<org>`.
- **Both lists are empty** — confirm `--org` matches your organization and that
  you have active PRs there. Try `prviewer --debug` and inspect the log file.
- **Counts show `?`** — the per-PR threads request failed (transient API error
  or permissions); the next refresh usually clears it.
- **401 after a long idle** — the token is refreshed automatically; if it
  persists, re-run `az login`.

## License

[MIT](LICENSE) © Denis Rodionov.
