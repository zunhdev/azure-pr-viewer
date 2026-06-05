# Installation (manual & from source)

The easiest ways to install are **Homebrew** (macOS) and **Scoop** (Windows) —
see the [README](../README.md#-install). This page covers the manual and
source-build options.

## Download a prebuilt binary

Grab the archive for your OS/arch from the
[Releases](https://github.com/zunhdev/azure-pr-viewer/releases) page and extract
it (`tar.gz` on macOS/Linux, `zip` on Windows). It contains a single executable,
`azpr` (`azpr.exe` on Windows) — put it somewhere on your `PATH`.

### macOS / Linux

For a system-wide install drop it in `/usr/local/bin` (already on the default
`PATH`), or for a user-only install use `~/.local/bin`:

```sh
# system-wide (asks for your password)
sudo install -m 0755 azpr /usr/local/bin/azpr

# or, just for you (make sure ~/.local/bin is on your PATH)
mkdir -p ~/.local/bin && install -m 0755 azpr ~/.local/bin/azpr
```

`install` copies the file and sets the executable bit in one step. If you only
`cp` it, run `chmod +x azpr` so it can be launched.

### Windows

There's no standard `bin` directory, so create one and add it to your `PATH`.
In PowerShell:

```powershell
$dir = "$env:LOCALAPPDATA\Programs\azpr"
New-Item -ItemType Directory -Force -Path $dir | Out-Null
Move-Item -Force .\azpr.exe $dir
# add it to your user PATH (one-time; open a new terminal afterwards)
[Environment]::SetEnvironmentVariable(
  "Path", [Environment]::GetEnvironmentVariable("Path", "User") + ";$dir", "User")
```

Then open a fresh terminal and run `azpr`.

> **First-launch warning on a raw download.** The release binaries aren't
> code-signed yet, so the first launch may be blocked: on **macOS** Gatekeeper
> says the app "cannot be opened" — right-click → Open, or run
> `xattr -d com.apple.quarantine ./azpr`; on **Windows** SmartScreen shows a
> warning — click *More info → Run anyway*. Installing via **Homebrew** or
> **Scoop** avoids this entirely. (Signing/notarization is planned.)

## Install with Go

```sh
go install github.com/zunhdev/azure-pr-viewer/cmd/azpr@latest
```

## Build from source

```sh
git clone https://github.com/zunhdev/azure-pr-viewer && cd azure-pr-viewer

# just run it (no install — compiles to a temp dir, ideal for a quick try):
go run ./cmd/azpr --org contoso

# or build a binary into ./bin:
go build -o bin/azpr ./cmd/azpr   # produces ./bin/azpr
# or, with mise (see docs/development.md): mise run build
# or install into your GOBIN:
go install ./cmd/azpr
```
