# How it works & architecture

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
cmd/azpr/main.go        Entrypoint: flags → config → preflight auth → run TUI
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
