# AGENTS.md

Guidance for AI coding agents (Claude Code, Cursor, etc.) working in this repo.

## What this is

`azure-pr-viewer` — a terminal dashboard (Bubble Tea TUI) for Azure DevOps pull
requests. It authenticates via the Azure CLI (`az`), then shows the PRs you
created and the PRs awaiting your review, refreshing periodically.

- Module path: `github.com/zunhdev/azure-pr-viewer`
- Go: 1.26+ (see `go.mod`). Pure Go, no CGO.
- Runtime dependency: the `az` CLI must be on `PATH` and signed in (`az login`).

## Commands

Tools (Go, golangci-lint, gofumpt, goreleaser, govulncheck) AND tasks are
defined in `mise.toml`. Run `mise install` once, then `mise tasks` to list tasks.

```sh
mise run build               # compile to ./bin/prviewer (embeds version via ldflags)
mise run run -- --org contoso
mise run test                # go test ./...   (CI runs with -race)
mise run vet                 # go vet ./...
mise run lint                # golangci-lint run   (config: .golangci.yml, v2 schema)
mise run fmt                 # gofumpt -w .
mise run vuln                # govulncheck ./...
mise run check               # fmt + vet + lint + test
mise run snapshot            # goreleaser release --snapshot --clean  (release dry-run)
```

Before committing, run `mise run check`. CI runs the same on Linux, macOS, and
Windows, plus `govulncheck`.

## Architecture

Layered, with one testable network seam:

- `cmd/prviewer/main.go` — entrypoint: flags → config → preflight auth → run TUI.
- `internal/config` — settings resolution (precedence: flags > env > file >
  defaults). Nothing else reads the environment.
- `internal/azure` — the **only** network layer. `Client.FetchDashboard` is the
  single high-level operation, exercised end-to-end via an `httptest` server.
  `token.go` wraps the `az` CLI for tokens (cache + refresh).
- `internal/tui` — Elm architecture (model / update / view). The model is
  mutated **only** on the UI goroutine; every network call is a `tea.Cmd` that
  returns a message.

## Conventions

- Formatting: `gofumpt` + organized imports (`goimports`, local-prefix
  `github.com/zunhdev/azure-pr-viewer`). Enforced in CI.
- Tests: standard `testing`, table-driven, `net/http/httptest` for the API.
  Keep the `FetchDashboard` httptest coverage in sync with client changes.
- Tabs for indentation in Go (see `.editorconfig`).
- The `~/.config/azure-pr-viewer/...` config-dir name is user-facing — do not
  rename it when touching the module path.
