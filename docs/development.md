# Development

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

See [CONTRIBUTING.md](../CONTRIBUTING.md) for the full contributor workflow and
how releases are cut.
