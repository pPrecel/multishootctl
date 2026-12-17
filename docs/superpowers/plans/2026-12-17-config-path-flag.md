# `--config` flag Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let the user point `msctl` at a non-default `config.yaml` via a `--config` flag and `MSCTL_CONFIG` env var, defaulting to `$HOME/.msctl/config.yaml`.

**Architecture:** Add `config.LoadFrom(path)` holding the current `Load()` body; reduce `Load()` to a wrapper over the default path. In `cmd`, add a `resolveConfigPath(flag, env)` helper (next to `resolveKubeconfig`) implementing flag → env → default precedence, wired into `RunE`.

**Tech Stack:** Go 1.26, cobra, sigs.k8s.io/yaml. Tests are standard-library table-driven. CI runs `go vet ./...`, `go test ./... -race`, `go build ./...`.

---

### Task 1: `config.LoadFrom(path)` and `Load()` wrapper

**Files:**
- Modify: `internal/config/config.go:37-57` (the `Load` function)
- Test: `internal/config/config_test.go` (add new tests)

- [ ] **Step 1: Write the failing tests**

Add to `internal/config/config_test.go`:

```go
func TestLoadFrom_MissingFileReturnsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nope.yaml")

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom returned error: %v", err)
	}
	if cfg == nil {
		t.Fatal("LoadFrom returned nil config")
	}
	if len(cfg.Profiles) != 0 || cfg.DefaultProfile != "" {
		t.Fatalf("expected empty config, got %+v", cfg)
	}
}

func TestLoadFrom_ValidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := `
defaultProfile: dev
profiles:
  - name: dev
    gardenKubeconfig: /tmp/dev.kubeconfig
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom returned error: %v", err)
	}
	if cfg.DefaultProfile != "dev" || len(cfg.Profiles) != 1 {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestLoadFrom_MalformedNamesPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("profiles: [this is not: valid: yaml"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	_, err := LoadFrom(path)
	if err == nil {
		t.Fatal("expected error for malformed YAML, got nil")
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("error %q does not name path %q", err, path)
	}
}
```

Add `"strings"` to the test file's imports (the existing imports are `os`, `path/filepath`, `testing`).

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/config/ -run TestLoadFrom -v`
Expected: FAIL — `undefined: LoadFrom`.

- [ ] **Step 3: Implement `LoadFrom` and rewrite `Load`**

In `internal/config/config.go`, replace the current `Load` function (lines 35-57) with:

```go
// Load reads and parses $HOME/.msctl/config.yaml. A missing file yields an
// empty config and no error. A malformed file yields an error naming the path.
func Load() (*Config, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}
	return LoadFrom(path)
}

// LoadFrom reads and parses the config file at path. A missing file yields an
// empty config and no error. A malformed or invalid file yields an error
// naming the path.
func LoadFrom(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Config{}, nil
		}
		return nil, fmt.Errorf("reading config %q: %w", path, err)
	}
	var cfg Config
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config %q: %w", path, err)
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid config %q: %w", path, err)
	}
	return &cfg, nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/config/ -v`
Expected: PASS — the new `TestLoadFrom_*` tests pass and every existing `TestLoad_*` test still passes (they exercise `Load`, now a wrapper).

- [ ] **Step 5: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go
git commit -m "feat(config): add LoadFrom to read config from an arbitrary path"
```

---

### Task 2: `resolveConfigPath` helper in `cmd`

**Files:**
- Modify: `cmd/resolve.go` (add the helper)
- Test: `cmd/resolve_test.go` (add new test)

- [ ] **Step 1: Write the failing test**

Add to `cmd/resolve_test.go`:

```go
func TestResolveConfigPath_Precedence(t *testing.T) {
	// Flag wins over env.
	if got, err := resolveConfigPath("/flag.yaml", "/env.yaml"); err != nil || got != "/flag.yaml" {
		t.Fatalf("flag: got %q err %v", got, err)
	}
	// Env wins when no flag.
	if got, err := resolveConfigPath("", "/env.yaml"); err != nil || got != "/env.yaml" {
		t.Fatalf("env: got %q err %v", got, err)
	}
	// Default (from config.Path) when neither set.
	want, err := config.Path()
	if err != nil {
		t.Fatalf("config.Path: %v", err)
	}
	if got, err := resolveConfigPath("", ""); err != nil || got != want {
		t.Fatalf("default: got %q want %q err %v", got, want, err)
	}
}
```

`cmd/resolve_test.go` already imports `github.com/pPrecel/multishootctl/internal/config`, so no import change is needed.

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./cmd/ -run TestResolveConfigPath -v`
Expected: FAIL — `undefined: resolveConfigPath`.

- [ ] **Step 3: Implement `resolveConfigPath`**

Append to `cmd/resolve.go` (it already has `package cmd` and imports `github.com/pPrecel/multishootctl/internal/config`):

```go
// resolveConfigPath picks the config file path: the flag value if set, else
// the env value if set, else the default $HOME/.msctl/config.yaml.
func resolveConfigPath(flag, env string) (string, error) {
	if flag != "" {
		return flag, nil
	}
	if env != "" {
		return env, nil
	}
	return config.Path()
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./cmd/ -run TestResolveConfigPath -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add cmd/resolve.go cmd/resolve_test.go
git commit -m "feat(cmd): add resolveConfigPath precedence helper"
```

---

### Task 3: Wire `--config` into the root command

**Files:**
- Modify: `cmd/root.go:15-23` (flag var block), `cmd/root.go:28-36` (RunE config load), `cmd/root.go:58-66` (flag registration)

- [ ] **Step 1: Add the flag variable**

In `cmd/root.go`, in the `var` block at the top of `NewRootCommand` (currently lines 16-22), add a line after `var kubeconfig string`:

```go
	var kubeconfig string
	var configPath string
```

- [ ] **Step 2: Resolve the path and load from it in RunE**

In `cmd/root.go`, replace the opening of the `RunE` body (currently):

```go
			cfg, err := config.Load()
			if err != nil {
				return err
			}
```

with:

```go
			resolvedConfig, err := resolveConfigPath(configPath, os.Getenv("MSCTL_CONFIG"))
			if err != nil {
				return err
			}
			cfg, err := config.LoadFrom(resolvedConfig)
			if err != nil {
				return err
			}
```

(`os` is already imported in `cmd/root.go`.)

- [ ] **Step 3: Register the flag**

In `cmd/root.go`, add after the `--kubeconfig` registration (`cmd.Flags().StringVar(&kubeconfig, ...)`, line 58):

```go
	cmd.Flags().StringVar(&configPath, "config", "", "path to the config file (defaults to $HOME/.msctl/config.yaml; or set MSCTL_CONFIG)")
```

- [ ] **Step 4: Verify it builds, vets, and all tests pass**

Run: `go vet ./... && go build ./... && go test ./... -race`
Expected: PASS across all packages.

- [ ] **Step 5: Manual smoke check**

Run:

```bash
go run . --config /tmp/does-not-exist.yaml --help
```

Expected: the help text prints and lists `--config` with its description; no error about the missing file (a missing explicit path yields an empty config, and `--help` short-circuits before any garden work anyway).

- [ ] **Step 6: Commit**

```bash
git add cmd/root.go
git commit -m "feat(cmd): add --config flag and MSCTL_CONFIG env var"
```

---

### Task 4: Document the flag in the README

**Files:**
- Modify: `README.md` (the "Configuration" section)

Follow the Kyma doc guidelines (`kyma-doc-guidelines` skill): active voice, US English, code font for flags/paths/env vars, single unwrapped lines per paragraph.

- [ ] **Step 1: Add a paragraph on the config path**

In `README.md`, in the "Configuration" section, immediately after the first paragraph (the one beginning "`msctl` optionally reads a configuration file from `$HOME/.msctl/config.yaml`."), add:

```markdown
To read the config file from a different location, pass `--config` or set `MSCTL_CONFIG`. The flag takes precedence over the environment variable, which takes precedence over the `$HOME/.msctl/config.yaml` default:

```bash
msctl --config ./msctl.yaml -p dev get pods -A
```

A missing file at the given path is treated the same as a missing default file: `msctl` applies no config. A malformed file is an error naming the path.
```

- [ ] **Step 2: Verify the rendered Markdown**

Run: `git diff README.md`
Expected: the new paragraph and fenced `bash` block appear in the Configuration section, with the code fences balanced.

- [ ] **Step 3: Commit**

```bash
git add README.md
git commit -m "docs: document the --config flag and MSCTL_CONFIG"
```

---

## Self-Review

**Spec coverage:**
- Goal / precedence (flag → env → default) — Task 2 (helper), Task 3 (wiring). ✓
- `LoadFrom` + `Load` wrapper, path named in errors — Task 1. ✓
- Missing explicit path → empty config, no error — Task 1 (`TestLoadFrom_MissingFileReturnsEmpty`), Task 3 Step 5 (smoke). ✓
- Malformed file errors naming the path — Task 1 (`TestLoadFrom_MalformedNamesPath`). ✓
- Scope: no change to `rootDir()`/`paths.go`, schema, or a short alias — honored; no task touches them. ✓
- Testing plan (config package + cmd helper) — Tasks 1 and 2. ✓
- README documentation — Task 4 (not in the spec's test section but required by the user's docs workflow). ✓

**Placeholder scan:** none — every code and command step is concrete.

**Type consistency:** `LoadFrom(path string) (*Config, error)` and `resolveConfigPath(flag, env string) (string, error)` are used identically in every task that references them; flag name `--config`, env `MSCTL_CONFIG`, and var `configPath` are consistent throughout.
