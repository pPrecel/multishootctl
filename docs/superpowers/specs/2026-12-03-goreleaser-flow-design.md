# Design: GoReleaser release flow for multishootctl

## Goal

Automate releasing `msctl`: pushing a `vX.Y.Z` git tag triggers a GitHub Actions workflow that runs GoReleaser to build cross-platform binaries, publish a GitHub Release with archives and checksums, and commit an updated Homebrew formula to `pPrecel/homebrew-tap`. This mirrors the author's `pPrecel/pkup-gen` setup, modernized to current action and GoReleaser versions.

## Context

- `multishootctl` builds the `msctl` binary. `main.go` is a 3-line shim; all CLI logic lives in the `cmd` package (cobra).
- Existing CI is `.github/workflows/ci.yaml` (vet, test, build on push/PR to `main`). The release flow is separate and must not change CI.
- The tap repo `pPrecel/homebrew-tap` already exists with a `Formula/` directory and is used by pkup-gen. Install form: `brew install pPrecel/tap/msctl`.
- The repository license is Apache-2.0 (`LICENSE`).

## Changes

### 1. Version variables and `version` command (`cmd/version.go`, new)

`main.go` has no build-info variables. Add them in the `cmd` package (not `main`), since that is where all CLI logic lives and `main.go` is a shim.

- Package-level exported vars in `cmd`: `Version = "dev"`, `Commit = ""`, `Date = ""`.
- A `msctl version` subcommand that prints version, commit, date, and `runtime.Version()`/GOOS/GOARCH.
- Register the subcommand on the root command.

GoReleaser injects the values with ldflags:
`-X github.com/pPrecel/multishootctl/cmd.Version=v{{.Version}}`,
`-X github.com/pPrecel/multishootctl/cmd.Commit={{.Commit}}`,
`-X github.com/pPrecel/multishootctl/cmd.Date={{.CommitDate}}`.

This is the only code change; everything else is configuration.

### 2. `.goreleaser.yaml` (new, repo root)

Modeled on pkup-gen, trimmed and adjusted:

```yaml
version: 2

env:
  - GO111MODULE=on

before:
  hooks:
    - go mod tidy

builds:
  - env:
      - CGO_ENABLED=0
    binary: msctl
    main: ./main.go
    ldflags:
      - -s
      - -w
      - -X github.com/pPrecel/multishootctl/cmd.Version=v{{.Version}}
      - -X github.com/pPrecel/multishootctl/cmd.Commit={{.Commit}}
      - -X github.com/pPrecel/multishootctl/cmd.Date={{.CommitDate}}
    goos:
      - linux
      - darwin
    goarch:
      - amd64
      - arm64

archives:
  - files:
      - README.md
      - LICENSE

brews:
  - homepage: "https://github.com/pPrecel/multishootctl"
    description: "Run a kubectl command across every Gardener Shoot in a project."
    repository:
      owner: pPrecel
      name: homebrew-tap
    commit_msg_template: "Brew formula update for {{ .ProjectName }} version {{ .Tag }}"
    directory: Formula
    license: "Apache-2.0"
    test: |
      system "#{bin}/msctl", "version"
    install: |
      bin.install "msctl"

checksum:
  name_template: 'checksums.txt'
snapshot:
  version_template: "{{ incpatch .Version }}"
changelog:
  sort: asc
```

Differences from pkup-gen: no `PKUP_GEN_CLIENT_ID` ldflag, `binary`/`install` use `msctl`, `goarch` trimmed to `amd64`/`arm64` (no 386/arm/goarm), license `Apache-2.0`, `test` runs `msctl version`, ldflags target the `cmd` package.

### 3. `.github/workflows/release.yml` (new)

Modernized versus pkup-gen (which pins deprecated `actions/checkout@v2`, `setup-go@v3`, `goreleaser-action@v2.7.0`):

```yaml
name: release

on:
  push:
    tags:
      - 'v*'

permissions:
  contents: write

jobs:
  release:
    runs-on: ubuntu-latest
    steps:
      - name: Checkout
        uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - name: Set up Go
        uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
          cache: true

      - name: GoReleaser
        uses: goreleaser/goreleaser-action@v6
        with:
          args: release --clean
        env:
          GITHUB_TOKEN: ${{ secrets.GORELEASER_GITHUB_TOKEN }}
```

`GORELEASER_GITHUB_TOKEN` is a PAT (same secret name as pkup-gen) with write access to both this repo (GitHub Release) and `pPrecel/homebrew-tap` (formula commit). The default `GITHUB_TOKEN` cannot push to a second repository, so a PAT is required.

### 4. Documentation

Update `README.md` Installation section to add Homebrew as the recommended install, keeping `go install`:

```bash
brew install pPrecel/tap/msctl
```

Follow the Kyma documentation guidelines for the README edit.

## Testing and verification

- `go build ./... && ./msctl version` — confirms the version command exists and ldflag targets resolve (shows `dev` without injection).
- `goreleaser check` — validates `.goreleaser.yaml` syntax and schema.
- `goreleaser release --snapshot --clean` — full local dry run: builds every archive and the formula, publishes nothing. Proves the pipeline before any real tag.
- Existing `go vet ./...` and `go test ./...` still pass (the only code change is additive).

## Out of scope

- Signing (cosign), SBOMs, Docker images, and `nfpms` (deb/rpm) packaging.
- Windows and 386/arm builds (msctl shells out to kubectl in a POSIX-ish environment).
- Changing the existing CI workflow.
- Creating or rotating the `GORELEASER_GITHUB_TOKEN` secret — the author adds it to the repository secrets (a PAT with write to this repo and the tap).

## Manual prerequisite (author)

Ensure the `GORELEASER_GITHUB_TOKEN` repository secret exists on `multishootctl`, holding a PAT with `repo` scope that can write to both `pPrecel/multishootctl` and `pPrecel/homebrew-tap`.
