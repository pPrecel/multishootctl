# GoReleaser Release Flow Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a tag-triggered GoReleaser flow that builds `msctl`, publishes a GitHub Release, and updates the Homebrew formula in `pPrecel/homebrew-tap`.

**Architecture:** One small code change (version variables + `version` subcommand in the `cmd` package) plus three new files: `.goreleaser.yaml`, `.github/workflows/release.yml`, and a README install section. GoReleaser injects build info via ldflags and handles cross-compilation, the GitHub Release, and the tap commit.

**Tech Stack:** Go, cobra, GoReleaser v2, GitHub Actions.

---

## File Structure

- `cmd/version.go` (new) — exported `Version`/`Commit`/`Date` vars and a `newVersionCommand()` returning the `version` cobra subcommand.
- `cmd/version_test.go` (new) — tests the command prints the values.
- `cmd/root.go` (modify) — register the version subcommand on the root command.
- `.goreleaser.yaml` (new, repo root) — build/archive/brew/checksum config.
- `.github/workflows/release.yml` (new) — tag-triggered release job.
- `README.md` (modify) — Homebrew install section.

The ldflag path is `github.com/pPrecel/multishootctl/cmd.Version` etc., so the vars MUST be exported (capitalized) in package `cmd`.

---

## Task 1: Version variables and `version` subcommand

**Files:**
- Create: `cmd/version.go`
- Test: `cmd/version_test.go`

- [ ] **Step 1: Write the failing test**

Create `cmd/version_test.go`:

```go
package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersionCommand_PrintsBuildInfo(t *testing.T) {
	// Save and restore package vars.
	origV, origC, origD := Version, Commit, Date
	t.Cleanup(func() { Version, Commit, Date = origV, origC, origD })

	Version, Commit, Date = "v1.2.3", "abc1234", "2026-12-03"

	cmd := newVersionCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("version command returned error: %v", err)
	}

	got := out.String()
	for _, want := range []string{"v1.2.3", "abc1234", "2026-12-03"} {
		if !strings.Contains(got, want) {
			t.Fatalf("version output %q missing %q", got, want)
		}
	}
}

func TestVersionDefaults(t *testing.T) {
	// Without ldflag injection the default version is "dev".
	if Version != "dev" {
		t.Fatalf("default Version = %q, want \"dev\"", Version)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./cmd/ -run "TestVersionCommand_PrintsBuildInfo|TestVersionDefaults" -v`
Expected: FAIL — `undefined: newVersionCommand` (and `Version`/`Commit`/`Date`).

- [ ] **Step 3: Write minimal implementation**

Create `cmd/version.go`:

```go
package cmd

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
)

// Build information. Overridden at release time by GoReleaser via ldflags:
//   -X github.com/pPrecel/multishootctl/cmd.Version=...
//   -X github.com/pPrecel/multishootctl/cmd.Commit=...
//   -X github.com/pPrecel/multishootctl/cmd.Date=...
var (
	Version = "dev"
	Commit  = ""
	Date    = ""
)

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the msctl version and build information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "msctl %s\n", Version)
			fmt.Fprintf(out, "commit: %s\n", Commit)
			fmt.Fprintf(out, "built:  %s\n", Date)
			fmt.Fprintf(out, "go:     %s %s/%s\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)
			return nil
		},
	}
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./cmd/ -run "TestVersionCommand_PrintsBuildInfo|TestVersionDefaults" -v`
Expected: PASS (both).

- [ ] **Step 5: Commit**

```bash
git add cmd/version.go cmd/version_test.go
git commit -m "feat(cmd): add version variables and version subcommand"
```

---

## Task 2: Register the version subcommand

**Files:**
- Modify: `cmd/root.go`

- [ ] **Step 1: Add the subcommand registration**

In `cmd/root.go`, inside `NewRootCommand()`, after the command is constructed and its flags are registered, before `return cmd`, add:

```go
	cmd.AddCommand(newVersionCommand())
```

Place it immediately before the final `return cmd` line.

- [ ] **Step 2: Build and run the version command**

Run: `go build -o /tmp/msctl-plan . && /tmp/msctl-plan version`
Expected output (values will be the defaults):
```
msctl dev
commit:
built:
go:     go1.26.8 <os>/<arch>
```

- [ ] **Step 3: Confirm ldflag injection works end to end**

Run:
```bash
go build -o /tmp/msctl-plan -ldflags "-X github.com/pPrecel/multishootctl/cmd.Version=v9.9.9 -X github.com/pPrecel/multishootctl/cmd.Commit=deadbee -X github.com/pPrecel/multishootctl/cmd.Date=2026-01-01" . && /tmp/msctl-plan version
```
Expected: output shows `msctl v9.9.9`, `commit: deadbee`, `built:  2026-01-01`. This proves the ldflag paths in the plan match the real symbols. Then: `rm -f /tmp/msctl-plan`.

- [ ] **Step 4: Run the full test suite**

Run: `go test ./... && go vet ./...`
Expected: all PASS, vet clean.

- [ ] **Step 5: Commit**

```bash
git add cmd/root.go
git commit -m "feat(cmd): register the version subcommand"
```

---

## Task 3: Add `.goreleaser.yaml`

**Files:**
- Create: `.goreleaser.yaml`

- [ ] **Step 1: Create the config**

Create `.goreleaser.yaml` in the repo root:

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

- [ ] **Step 2: Install goreleaser if absent**

Check: `command -v goreleaser || go install github.com/goreleaser/goreleaser/v2@latest`
Note: this installs to `$(go env GOPATH)/bin`. Ensure that is on PATH for the next steps, or call it by full path `$(go env GOPATH)/bin/goreleaser`.
If `go install` fails (network/toolchain), report DONE_WITH_CONCERNS and skip Steps 3-4; the config is still committed and will be validated by CI on the first tag.

- [ ] **Step 3: Validate the config**

Run: `goreleaser check`
Expected: `1 configuration file(s) validated` / no errors.

- [ ] **Step 4: Full local dry run (builds everything, publishes nothing)**

Run: `goreleaser release --snapshot --clean`
Expected: completes successfully; a `dist/` directory is created with archives for linux/darwin amd64/arm64, `checksums.txt`, and a generated formula. Spot-check:
```bash
ls dist/ && test -f dist/checksums.txt && echo "checksums present"
```
Then clean up: `rm -rf dist/`.

Note: `dist/` must not be committed. Verify it is ignored or add `dist/` to `.gitignore` in this step if not already present (`grep -q '^dist/' .gitignore || echo 'dist/' >> .gitignore`).

- [ ] **Step 5: Commit**

```bash
git add .goreleaser.yaml .gitignore
git commit -m "ci: add goreleaser configuration"
```

---

## Task 4: Add the release workflow

**Files:**
- Create: `.github/workflows/release.yml`

- [ ] **Step 1: Create the workflow**

Create `.github/workflows/release.yml`:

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

- [ ] **Step 2: Validate workflow YAML**

Run: `python3 -I -c "import yaml,sys; yaml.safe_load(open('.github/workflows/release.yml')); print('valid yaml')"`
Expected: `valid yaml`.

- [ ] **Step 3: Sanity-check the trigger and token**

Run: `grep -nE "tags:|v\\*|GORELEASER_GITHUB_TOKEN|release --clean" .github/workflows/release.yml`
Expected: the tag filter `v*`, the `--clean` args, and the `GORELEASER_GITHUB_TOKEN` secret all appear.

- [ ] **Step 4: Commit**

```bash
git add .github/workflows/release.yml
git commit -m "ci: add tag-triggered release workflow"
```

---

## Task 5: Document Homebrew installation

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Invoke the docs skill**

Before editing `README.md`, invoke the `kyma-doc-guidelines` skill and follow it.

- [ ] **Step 2: Add a Homebrew install option**

In `README.md`, find the `## Installation` section. It currently shows only `go install`. Add Homebrew as the first option, keeping `go install` as an alternative. Write each paragraph as a single unwrapped line (no hard wrapping). The result should read:

````markdown
## Installation

Install with Homebrew:

```bash
brew install pPrecel/tap/msctl
```

Or install the binary with Go:

```bash
go install github.com/pPrecel/multishootctl@latest
```
````

- [ ] **Step 3: Verify**

Run: `grep -n "brew install pPrecel/tap/msctl" README.md`
Expected: the line is present.

- [ ] **Step 4: Commit**

```bash
git add README.md
git commit -m "docs: document Homebrew installation"
```

---

## Task 6: Final verification

- [ ] **Step 1: Format, vet, test**

Run: `gofmt -l . && go vet ./... && go test ./...`
Expected: `gofmt -l .` prints nothing; vet silent; all tests PASS.

- [ ] **Step 2: Re-validate goreleaser config (if installed)**

Run: `command -v goreleaser && goreleaser check || echo "goreleaser not installed; CI will validate on tag"`
Expected: either `validated` or the skip note.

- [ ] **Step 3: Confirm no stray artifacts staged**

Run: `git status --short`
Expected: clean (no `dist/`, no `/msctl` binary). If `dist/` or a built binary appears, confirm it is gitignored.

---

## Self-Review Notes

- **Spec coverage:** version vars + command (Tasks 1-2), ldflags path match verified (Task 2 Step 3), `.goreleaser.yaml` with trimmed goarch + Apache-2.0 + msctl binary + tap repo (Task 3), local dry run (Task 3 Step 4), release workflow with `v*` trigger + modern actions + PAT secret (Task 4), README Homebrew section (Task 5). All spec sections map to a task.
- **Type/path consistency:** ldflag symbol path `github.com/pPrecel/multishootctl/cmd.Version` is identical in `.goreleaser.yaml` (Task 3), the verification build (Task 2 Step 3), and the var declaration (Task 1). Binary name `msctl` consistent across goreleaser `binary`, `install`, `test`, and the version command's output.
- **Secret dependency:** The workflow relies on `GORELEASER_GITHUB_TOKEN` existing in repo secrets — a manual prerequisite the author handles (documented in the spec, out of scope for code).
- **No placeholders:** every file's full content is in the plan.
