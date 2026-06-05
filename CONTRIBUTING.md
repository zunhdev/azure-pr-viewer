# Contributing

Thanks for your interest in improving `azure-pr-viewer`!

## Prerequisites

- **[Azure CLI](https://learn.microsoft.com/cli/azure/install-azure-cli)** (`az`)
  on your `PATH`, signed in (`az login`) — needed to run the app, not to build it.
- The toolchain (Go + linter/formatter/release/vuln tools) is pinned in
  [`mise.toml`](mise.toml). Install [mise](https://mise.jdx.dev) once, then:

  ```sh
  mise install   # installs Go, golangci-lint, gofumpt, goreleaser, govulncheck
  ```

  CI uses the same `mise.toml`, so your local versions match CI exactly. If you
  prefer not to use mise, install **Go 1.26+** and those tools yourself.

## Development workflow

Tasks are defined in `mise.toml`; run `mise tasks` to list them.

```sh
mise run build               # compile to ./bin/prviewer
mise run run -- --org <org>  # build & run with flags
mise run test                # go test ./...
mise run vet
mise run lint                # golangci-lint run
mise run fmt                 # gofumpt -w .
mise run vuln                # govulncheck ./...
```

Before opening a PR, please run `mise run check` (fmt + vet + lint + test). CI
runs the same checks on Linux, macOS, and Windows, plus `go test -race` and a
`govulncheck` scan.

## Code style

- Code is formatted with **gofumpt** and imports are organized with **goimports**
  (local prefix `github.com/zunhdev/azure-pr-viewer`). The editor configs in
  `.vscode/` and `.zed/` set this up automatically on save.
- Keep the architecture boundaries (see [AGENTS.md](AGENTS.md)): `config` owns
  settings, `azure` is the only network layer, `tui` mutates its model only on
  the UI goroutine.
- Add or update tests for behavior changes. The `azure` client is tested
  end-to-end with `net/http/httptest`.

## Pull requests

- Branch off `main`, keep PRs focused, and write a clear description.
- Conventional-commit-style prefixes (`feat:`, `fix:`, `docs:`, etc.) are
  appreciated — the release changelog groups by them.

## Cutting a release (maintainers)

Releases are automated with GoReleaser via GitHub Actions.

1. Make sure `main` is green.
2. (Optional) Dry-run locally: `mise run snapshot` and inspect `./dist`.
3. Tag and push:

   ```sh
   git tag v0.1.0
   git push origin v0.1.0
   ```

The `Release` workflow builds binaries for Linux/macOS/Windows (amd64 + arm64),
generates archives, `checksums.txt`, and a changelog, and publishes a GitHub
Release. `GITHUB_TOKEN` is provided automatically by Actions.
