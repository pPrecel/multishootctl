# config.yaml Profile Mechanism Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an optional `$HOME/.msctl/config.yaml` with named profiles (garden kubeconfig + shoot selectors) selectable via `--profile`/`-p`, with a `defaultProfile` fallback.

**Architecture:** A new `config.go` in the existing `internal/config` package defines `Config`/`Profile` types, loads and validates the YAML, and resolves the active profile. `cmd/root.go` consumes it: the profile supplies the garden kubeconfig (overridden by `--kubeconfig`/env) and selector defaults (merged by AND with the `-l`/`--field-selector` flags). `ListShoots` is unchanged.

**Tech Stack:** Go, cobra, `sigs.k8s.io/yaml` (already in the module graph), standard `testing`.

---

## File Structure

- `internal/config/config.go` (new) — `Config`/`Profile` types, `ConfigPath`, `Load`, validation, `Profile(name)`, `Resolve(flagProfile)`.
- `internal/config/config_test.go` (new) — unit tests for load/validation/resolution.
- `cmd/resolve.go` (new) — pure helpers `resolveKubeconfig` and `mergeSelectors` so command wiring is testable without a cluster.
- `cmd/resolve_test.go` (new) — table tests for the two helpers.
- `cmd/root.go` (modify) — add `--profile`/`-p`, load config, resolve profile, apply precedence, pass merged selectors to `run()`.
- `README.md` (modify) — document config.yaml, profiles, `--profile`, precedence.

Note: `internal/config/paths.go` already defines `rootDir()` (returns `$HOME/.msctl`). `config.go` reuses it. Tests set `HOME` with `t.Setenv("HOME", t.TempDir())`, matching `paths_test.go`.

---

## Task 1: Config types and path

**Files:**
- Create: `internal/config/config.go`
- Test: `internal/config/config_test.go`

- [ ] **Step 1: Write the failing test**

Add to a new file `internal/config/config_test.go`:

```go
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigPath_UnderHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	got, err := ConfigPath()
	if err != nil {
		t.Fatalf("ConfigPath returned error: %v", err)
	}
	want := filepath.Join(home, ".msctl", "config.yaml")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func writeConfig(t *testing.T, home, body string) {
	t.Helper()
	dir := filepath.Join(home, ".msctl")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(body), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/config/ -run TestConfigPath_UnderHome -v`
Expected: FAIL — `undefined: ConfigPath`.

- [ ] **Step 3: Write minimal implementation**

Create `internal/config/config.go`:

```go
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"sigs.k8s.io/yaml"
)

// Profile is one named set of msctl settings in config.yaml.
type Profile struct {
	Name             string   `json:"name"`
	GardenKubeconfig string   `json:"gardenKubeconfig"`
	LabelSelectors   []string `json:"labelSelectors"`
	FieldSelectors   []string `json:"fieldSelectors"`
}

// Config is the parsed $HOME/.msctl/config.yaml.
type Config struct {
	DefaultProfile string    `json:"defaultProfile"`
	Profiles       []Profile `json:"profiles"`
}

// ConfigPath returns $HOME/.msctl/config.yaml without creating it.
func ConfigPath() (string, error) {
	root, err := rootDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "config.yaml"), nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/config/ -run TestConfigPath_UnderHome -v`
Expected: PASS. (If `sigs.k8s.io/yaml` is reported missing, run `go mod tidy` first; it is already in `go.sum` as an indirect dependency.)

- [ ] **Step 5: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go go.mod go.sum
git commit -m "feat(config): add Config/Profile types and ConfigPath"
```

---

## Task 2: Load with missing-file and parse handling

**Files:**
- Modify: `internal/config/config.go`
- Test: `internal/config/config_test.go`

- [ ] **Step 1: Write the failing tests**

Append to `internal/config/config_test.go`:

```go
func TestLoad_MissingFileReturnsEmpty(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg == nil {
		t.Fatal("Load returned nil config")
	}
	if len(cfg.Profiles) != 0 || cfg.DefaultProfile != "" {
		t.Fatalf("expected empty config, got %+v", cfg)
	}
}

func TestLoad_ValidFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeConfig(t, home, `
defaultProfile: dev
profiles:
  - name: dev
    gardenKubeconfig: /tmp/dev.kubeconfig
    labelSelectors:
      - env=dev
      - region in (eu,us)
    fieldSelectors:
      - metadata.name!=broken
`)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.DefaultProfile != "dev" {
		t.Fatalf("DefaultProfile = %q", cfg.DefaultProfile)
	}
	if len(cfg.Profiles) != 1 {
		t.Fatalf("got %d profiles", len(cfg.Profiles))
	}
	p := cfg.Profiles[0]
	if p.Name != "dev" || p.GardenKubeconfig != "/tmp/dev.kubeconfig" {
		t.Fatalf("profile = %+v", p)
	}
	if len(p.LabelSelectors) != 2 || p.LabelSelectors[1] != "region in (eu,us)" {
		t.Fatalf("labelSelectors = %v", p.LabelSelectors)
	}
	if len(p.FieldSelectors) != 1 || p.FieldSelectors[0] != "metadata.name!=broken" {
		t.Fatalf("fieldSelectors = %v", p.FieldSelectors)
	}
}

func TestLoad_MalformedYAMLErrors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeConfig(t, home, "profiles: [this is not: valid: yaml")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for malformed YAML, got nil")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/config/ -run TestLoad -v`
Expected: FAIL — `undefined: Load`.

- [ ] **Step 3: Write minimal implementation**

Add to `internal/config/config.go`:

```go
// Load reads and parses $HOME/.msctl/config.yaml. A missing file yields an
// empty config and no error. A malformed file yields an error naming the path.
func Load() (*Config, error) {
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}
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
	return &cfg, nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/config/ -run TestLoad -v`
Expected: PASS (all three).

- [ ] **Step 5: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go
git commit -m "feat(config): load config.yaml, tolerating a missing file"
```

---

## Task 3: Validation (duplicate names, bad defaultProfile)

**Files:**
- Modify: `internal/config/config.go`
- Test: `internal/config/config_test.go`

- [ ] **Step 1: Write the failing tests**

Append to `internal/config/config_test.go`:

```go
func TestLoad_DuplicateProfileNamesError(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeConfig(t, home, `
profiles:
  - name: dev
  - name: dev
`)

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for duplicate profile names, got nil")
	}
}

func TestLoad_DefaultProfileMustExist(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeConfig(t, home, `
defaultProfile: nope
profiles:
  - name: dev
`)

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for unknown defaultProfile, got nil")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/config/ -run "TestLoad_Duplicate|TestLoad_DefaultProfileMustExist" -v`
Expected: FAIL — both currently return nil error.

- [ ] **Step 3: Write minimal implementation**

In `internal/config/config.go`, add a `validate` method and call it from `Load` just before `return &cfg, nil`:

Replace the final `return &cfg, nil` in `Load` with:

```go
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid config %q: %w", path, err)
	}
	return &cfg, nil
```

Add the method:

```go
func (c *Config) validate() error {
	seen := make(map[string]bool, len(c.Profiles))
	for _, p := range c.Profiles {
		if seen[p.Name] {
			return fmt.Errorf("duplicate profile name %q", p.Name)
		}
		seen[p.Name] = true
	}
	if c.DefaultProfile != "" && !seen[c.DefaultProfile] {
		return fmt.Errorf("defaultProfile %q names no profile", c.DefaultProfile)
	}
	return nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/config/ -v`
Expected: PASS (all config tests, including the Task 2 ones still green).

- [ ] **Step 5: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go
git commit -m "feat(config): validate duplicate names and defaultProfile"
```

---

## Task 4: Profile lookup and Resolve

**Files:**
- Modify: `internal/config/config.go`
- Test: `internal/config/config_test.go`

- [ ] **Step 1: Write the failing tests**

Append to `internal/config/config_test.go`:

```go
func TestProfile_HitAndMiss(t *testing.T) {
	cfg := &Config{Profiles: []Profile{{Name: "dev"}, {Name: "prod"}}}

	p, err := cfg.Profile("prod")
	if err != nil {
		t.Fatalf("Profile(prod) error: %v", err)
	}
	if p.Name != "prod" {
		t.Fatalf("got %q", p.Name)
	}

	_, err = cfg.Profile("missing")
	if err == nil {
		t.Fatal("expected error for missing profile")
	}
}

func TestResolve_Precedence(t *testing.T) {
	cfg := &Config{
		DefaultProfile: "dev",
		Profiles:       []Profile{{Name: "dev"}, {Name: "prod"}},
	}

	// Explicit flag wins.
	p, err := cfg.Resolve("prod")
	if err != nil || p == nil || p.Name != "prod" {
		t.Fatalf("flag: p=%v err=%v", p, err)
	}

	// Falls back to defaultProfile.
	p, err = cfg.Resolve("")
	if err != nil || p == nil || p.Name != "dev" {
		t.Fatalf("default: p=%v err=%v", p, err)
	}

	// No flag and no default -> nil, nil.
	empty := &Config{Profiles: []Profile{{Name: "dev"}}}
	p, err = empty.Resolve("")
	if err != nil || p != nil {
		t.Fatalf("none: p=%v err=%v", p, err)
	}

	// Flag names a missing profile -> error.
	if _, err := cfg.Resolve("ghost"); err == nil {
		t.Fatal("expected error for missing flag profile")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/config/ -run "TestProfile_HitAndMiss|TestResolve_Precedence" -v`
Expected: FAIL — `undefined: ... Profile` / `Resolve`.

- [ ] **Step 3: Write minimal implementation**

Add to `internal/config/config.go`:

```go
import "strings" // add to the existing import block

// Profile returns the profile with the given name, or an error listing the
// available names when it is not found.
func (c *Config) Profile(name string) (*Profile, error) {
	var names []string
	for i := range c.Profiles {
		if c.Profiles[i].Name == name {
			return &c.Profiles[i], nil
		}
		names = append(names, c.Profiles[i].Name)
	}
	return nil, fmt.Errorf("profile %q not found; available: %s", name, strings.Join(names, ", "))
}

// Resolve selects the active profile: flagProfile if non-empty, else the
// defaultProfile if set, else nil. A named profile that does not exist is an
// error.
func (c *Config) Resolve(flagProfile string) (*Profile, error) {
	if flagProfile != "" {
		return c.Profile(flagProfile)
	}
	if c.DefaultProfile != "" {
		return c.Profile(c.DefaultProfile)
	}
	return nil, nil
}
```

Note: add `"strings"` to the existing `import (...)` block rather than a second import statement.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/config/ -v`
Expected: PASS (whole package).

- [ ] **Step 5: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go
git commit -m "feat(config): add Profile lookup and Resolve"
```

---

## Task 5: Command resolution helpers

**Files:**
- Create: `cmd/resolve.go`
- Test: `cmd/resolve_test.go`

- [ ] **Step 1: Write the failing tests**

Create `cmd/resolve_test.go`:

```go
package cmd

import (
	"testing"

	"github.com/pPrecel/multishootctl/internal/config"
)

func TestResolveKubeconfig_Precedence(t *testing.T) {
	prof := &config.Profile{GardenKubeconfig: "/profile.kc"}

	// Flag wins over env and profile.
	if got := resolveKubeconfig("/flag.kc", "/env.kc", prof); got != "/flag.kc" {
		t.Fatalf("flag: got %q", got)
	}
	// Env wins over profile when no flag.
	if got := resolveKubeconfig("", "/env.kc", prof); got != "/env.kc" {
		t.Fatalf("env: got %q", got)
	}
	// Profile used when no flag or env.
	if got := resolveKubeconfig("", "", prof); got != "/profile.kc" {
		t.Fatalf("profile: got %q", got)
	}
	// Nothing set -> empty.
	if got := resolveKubeconfig("", "", nil); got != "" {
		t.Fatalf("none: got %q", got)
	}
}

func TestMergeSelectors_ProfileAndFlag(t *testing.T) {
	prof := &config.Profile{
		LabelSelectors: []string{"env=dev", "region in (eu,us)"},
	}

	// Profile entries then flag, comma-joined.
	if got := mergeSelectors(prof.LabelSelectors, "tier=api"); got != "env=dev,region in (eu,us),tier=api" {
		t.Fatalf("merge: got %q", got)
	}
	// Empty flag dropped.
	if got := mergeSelectors(prof.LabelSelectors, ""); got != "env=dev,region in (eu,us)" {
		t.Fatalf("empty flag: got %q", got)
	}
	// Nil profile slice, only flag.
	if got := mergeSelectors(nil, "tier=api"); got != "tier=api" {
		t.Fatalf("only flag: got %q", got)
	}
	// Both empty -> empty.
	if got := mergeSelectors(nil, ""); got != "" {
		t.Fatalf("both empty: got %q", got)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./cmd/ -run "TestResolveKubeconfig_Precedence|TestMergeSelectors_ProfileAndFlag" -v`
Expected: FAIL — `undefined: resolveKubeconfig` / `mergeSelectors`.

- [ ] **Step 3: Write minimal implementation**

Create `cmd/resolve.go`:

```go
package cmd

import (
	"strings"

	"github.com/pPrecel/multishootctl/internal/config"
)

// resolveKubeconfig picks the garden kubeconfig: the flag value if set, else
// the env value, else the profile's gardenKubeconfig, else "".
func resolveKubeconfig(flag, env string, profile *config.Profile) string {
	if flag != "" {
		return flag
	}
	if env != "" {
		return env
	}
	if profile != nil {
		return profile.GardenKubeconfig
	}
	return ""
}

// mergeSelectors comma-joins the profile's selector entries followed by the
// flag value, dropping any empty pieces. The result is a single selector
// string whose requirements the API server AND-combines.
func mergeSelectors(profileSelectors []string, flag string) string {
	var parts []string
	for _, s := range profileSelectors {
		if s != "" {
			parts = append(parts, s)
		}
	}
	if flag != "" {
		parts = append(parts, flag)
	}
	return strings.Join(parts, ",")
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./cmd/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add cmd/resolve.go cmd/resolve_test.go
git commit -m "feat(cmd): add kubeconfig and selector resolution helpers"
```

---

## Task 6: Wire profile into the root command

**Files:**
- Modify: `cmd/root.go`

- [ ] **Step 1: Modify the command wiring**

In `cmd/root.go`:

Add a `profile` variable alongside the others at the top of `NewRootCommand`:

```go
	var profile string
```

Replace the `RunE` body (currently lines resolving `kubeconfig` from env and erroring) with:

```go
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			activeProfile, err := cfg.Resolve(profile)
			if err != nil {
				return err
			}

			kc := resolveKubeconfig(kubeconfig, os.Getenv("MSCTL_GARDEN_KUBECONFIG"), activeProfile)
			if kc == "" {
				return fmt.Errorf("no garden kubeconfig: set --kubeconfig, MSCTL_GARDEN_KUBECONFIG, or a profile with gardenKubeconfig")
			}

			var profileLabels, profileFields []string
			if activeProfile != nil {
				profileLabels = activeProfile.LabelSelectors
				profileFields = activeProfile.FieldSelectors
			}
			labelSelector := mergeSelectors(profileLabels, selector)
			fieldSelector := mergeSelectors(profileFields, fieldSelectorFlag)

			return run(cmd.Context(), kc, parallelism, raw, labelSelector, fieldSelector, args, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
```

Rename the existing `fieldSelector` flag variable to `fieldSelectorFlag` to avoid shadowing the merged local. Update its declaration and its `StringVar` binding:

```go
	var fieldSelectorFlag string
```
```go
	cmd.Flags().StringVar(&fieldSelectorFlag, "field-selector", "", "selector (field query) to filter shoots on, supports '=' and '!=' (e.g. --field-selector key1=value1,key2=value2)")
```

(The `-l/--selector` flag variable stays named `selector`; it is merged as-is.)

Register the new flag after the `--field-selector` line:

```go
	cmd.Flags().StringVarP(&profile, "profile", "p", "", "name of the profile in $HOME/.msctl/config.yaml to use (defaults to the config's defaultProfile)")
```

- [ ] **Step 2: Build and vet**

Run: `go build ./... && go vet ./...`
Expected: no output, exit 0. Fixes any leftover reference to the old `fieldSelector` variable name.

- [ ] **Step 3: Run the full test suite**

Run: `go test ./...`
Expected: PASS across all packages.

- [ ] **Step 4: Manual smoke check (missing config is non-fatal)**

Run: `HOME=$(mktemp -d) go run . 2>&1 | head -3`
Expected: the error `no garden kubeconfig: set --kubeconfig, MSCTL_GARDEN_KUBECONFIG, or a profile with gardenKubeconfig` (proves Load tolerates a missing config and the new error text shows).

- [ ] **Step 5: Commit**

```bash
git add cmd/root.go
git commit -m "feat(cmd): add --profile/-p and resolve kubeconfig and selectors from config"
```

---

## Task 7: Document the feature

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Invoke the docs skill**

Before editing `README.md`, invoke the `kyma-doc-guidelines` skill and follow it for the prose.

- [ ] **Step 2: Add a Configuration section and document `--profile`**

Add a `## Configuration` section to `README.md` after the Usage section. Write each paragraph and list item as a single unwrapped line (no hard wrapping). Content to cover:

- `msctl` optionally reads `$HOME/.msctl/config.yaml`. The file is not required; without it, `msctl` works exactly as before.
- The file has `defaultProfile` (optional) and `profiles[]`. Each profile has `name`, `gardenKubeconfig`, `labelSelectors[]`, and `fieldSelectors[]`.
- Include this example block:

````markdown
```yaml
defaultProfile: dev
profiles:
  - name: dev
    gardenKubeconfig: /path/to/dev-garden.kubeconfig
    labelSelectors:
      - env=dev
      - region in (eu,us)
    fieldSelectors:
      - metadata.name!=broken-shoot
  - name: prod
    gardenKubeconfig: /path/to/prod-garden.kubeconfig
    labelSelectors:
      - env=prod
```
````

- Select a profile with `--profile`/`-p <name>`; without it, `defaultProfile` is used; with neither, no profile is applied.
- Precedence: `--kubeconfig` and `MSCTL_GARDEN_KUBECONFIG` override a profile's `gardenKubeconfig`. The `-l`/`--selector` and `--field-selector` flags are combined (AND) with the profile's `labelSelectors`/`fieldSelectors`; all requirements must match.
- Multiple entries in `labelSelectors[]`/`fieldSelectors[]` are joined with commas and AND-combined by the Gardener API server.

Add a usage example:

```bash
msctl -p prod get pods -A
```

- [ ] **Step 3: Verify the docs render sensibly**

Run: `grep -n "profile\|config.yaml\|Configuration" README.md`
Expected: the new section and flag are present.

- [ ] **Step 4: Commit**

```bash
git add README.md
git commit -m "docs: document config.yaml profiles and --profile flag"
```

---

## Task 8: Final verification

- [ ] **Step 1: Format, vet, test**

Run:
```bash
gofmt -l . && go vet ./... && go test ./...
```
Expected: `gofmt -l .` prints nothing (no unformatted files); vet silent; all tests PASS.

- [ ] **Step 2: Confirm the full command help lists the flag**

Run: `go run . --help 2>&1 | grep -A1 profile`
Expected: the `--profile`/`-p` line appears.

- [ ] **Step 3: Commit any formatting fixes**

If `gofmt -l .` listed files, run `gofmt -w .`, then:
```bash
git add -A
git commit -m "style: gofmt"
```
Otherwise skip.

---

## Self-Review Notes

- **Spec coverage:** config.yaml location (Task 1), optional/missing-file (Task 2), valid parse incl. both selector lists (Task 2), validation of dup names + defaultProfile (Task 3), `Profile`/`Resolve` (Task 4), kubeconfig precedence flag>env>profile (Tasks 5–6), selector AND-merge profile+flag (Tasks 5–6), `--profile`/`-p` flag (Task 6), docs with precedence rules (Task 7). All spec sections map to a task.
- **Type consistency:** `Config`/`Profile` field names (`DefaultProfile`, `Profiles`, `Name`, `GardenKubeconfig`, `LabelSelectors`, `FieldSelectors`) are used identically in Tasks 1–6. Helpers `resolveKubeconfig`/`mergeSelectors` keep the same signatures from Task 5 definition to Task 6 use.
- **Flag variable rename:** Task 6 renames `fieldSelector` → `fieldSelectorFlag` to avoid shadowing; the `--selector` variable stays `selector`. This is the one modification to existing code beyond additions.
