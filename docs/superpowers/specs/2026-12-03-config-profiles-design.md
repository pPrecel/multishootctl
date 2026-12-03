# Design: `config.yaml` profile mechanism

## Goal

Let a user keep reusable settings in `$HOME/.msctl/config.yaml` instead of retyping flags. The config holds a list of named profiles; each profile bundles a garden kubeconfig and the shoot selectors to apply. A `--profile`/`-p` flag selects which profile to use, and a top-level `defaultProfile` names the one to use when the flag is omitted.

Config is entirely optional. With no config file, no `--profile`, and no `defaultProfile`, `msctl` behaves exactly as today.

## Config file

Location: `$HOME/.msctl/config.yaml` (same root dir as the existing per-project kubeconfig cache).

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

Fields:

- `defaultProfile` (string, optional) — name of the profile used when `--profile` is not given. If set, it must name an existing profile.
- `profiles[]` (list, optional):
  - `name` (string, required, unique across the list) — profile identifier used by `--profile`.
  - `gardenKubeconfig` (string, optional) — path to the garden project kubeconfig for this profile.
  - `labelSelectors[]` (list of strings, optional) — label-selector fragments, each in kubectl label-query syntax.
  - `fieldSelectors[]` (list of strings, optional) — field-selector fragments, each in kubectl field-query syntax.

## Selector semantics

Multiple entries in `labelSelectors[]` are joined with commas into one label-selector string; the same for `fieldSelectors[]`. Comma-joined requirements are **AND**-combined by the Kubernetes/Gardener API server (there is no OR across requirements; the only OR is the set-based `in (a,b)` operator within one key). This matches how `kubectl get -l 'a=1,b=2'` already behaves.

`metav1.ListOptions` carries a single `LabelSelector` and a single `FieldSelector` string, so comma-joining is the correct and only way to express multiple requirements in one list call. No extra list calls or client-side union.

Field selectors are limited to the fields the API server indexes for Shoots (for example `metadata.name`, `metadata.namespace`); an unsupported field is rejected server-side. `msctl` does not pre-validate — an invalid selector surfaces as the Shoot list error, consistent with the existing `--field-selector` flag.

## Resolution and precedence

On every run, `cmd/root.go`:

1. Loads the config with `config.Load()`. A missing file yields an empty config and no error.
2. Resolves the active profile: the `--profile` value if given; otherwise `defaultProfile`; otherwise none (nil profile).
3. Resolves the **garden kubeconfig** with this precedence (highest first):
   1. `--kubeconfig` flag
   2. `MSCTL_GARDEN_KUBECONFIG` environment variable
   3. active profile's `gardenKubeconfig`
   4. none → the existing "no garden kubeconfig" error, extended to mention `--profile`
4. Resolves the **label selector** passed to `ListShoots` by comma-joining, in order, the active profile's `labelSelectors[]` entries followed by the `-l/--selector` flag value (dropping empty pieces). The **field selector** is resolved the same way from the profile's `fieldSelectors[]` followed by `--field-selector`.

So CLI flags and profile selectors **merge** (AND): both always apply when both are present. The kubeconfig, by contrast, is a single value where the flag/env override the profile (flags win). These two rules are intentionally different: a kubeconfig is one path (override), selectors are additive constraints (merge).

## Changes

### `internal/config/config.go` (new)

```go
type Config struct {
    DefaultProfile string    `json:"defaultProfile"`
    Profiles       []Profile `json:"profiles"`
}

type Profile struct {
    Name             string   `json:"name"`
    GardenKubeconfig string   `json:"gardenKubeconfig"`
    LabelSelectors   []string `json:"labelSelectors"`
    FieldSelectors   []string `json:"fieldSelectors"`
}
```

- `ConfigPath() (string, error)` — returns `$HOME/.msctl/config.yaml` (reuses the package's existing `rootDir()`).
- `Load() (*Config, error)` — reads and parses the file with `sigs.k8s.io/yaml`. A missing file returns an empty `*Config` with nil error. A malformed file returns an error naming the path. After parsing, runs validation.
- Validation (invoked by `Load`): error on duplicate profile names; error if `defaultProfile` is set but names no existing profile.
- `(*Config) Profile(name string) (*Profile, error)` — returns the named profile, or an error listing the available names when not found.
- `(*Config) Resolve(flagProfile string) (*Profile, error)` — returns the `flagProfile` profile if non-empty; else the `defaultProfile` profile if set; else `(nil, nil)`.

`sigs.k8s.io/yaml` is already in the module graph (transitive via the k8s libraries) and decodes YAML through JSON, so the `json` struct tags above are honored. It becomes a direct dependency.

### `cmd/root.go`

- Add a `--profile`/`-p` string flag.
- In `RunE`: call `config.Load()`, then `cfg.Resolve(profile)`; surface any error.
- Replace the current kubeconfig resolution with the four-step precedence above.
- Compute the merged label and field selector strings from the active profile plus the existing `-l`/`--field-selector` flag values, then pass them to `run()` → `ListShoots` (whose signature is unchanged).
- A small helper joins non-empty selector pieces with commas.

`ListShoots` and the rest of `run()` are unchanged; only the two selector strings handed to it now include the profile contribution.

## Testing (TDD)

`internal/config/config_test.go` (new), using `t.Setenv("HOME", tmp)` to point at a temp dir:

- Missing file → empty config, no error.
- Valid file → fields populated, including both selector lists.
- Malformed YAML → error mentioning the path.
- Duplicate profile names → validation error.
- `defaultProfile` naming a missing profile → validation error.
- `Profile` hit and miss (miss lists available names).
- `Resolve`: explicit flag name wins; falls back to `defaultProfile`; returns nil when neither is set.

`cmd/root_test.go` (extend or add): a table test over the resolution helper(s) asserting kubeconfig precedence (flag > env > profile) and selector merge (profile entries + flag, comma-joined, empties dropped). Keep this at the level of the pure resolution functions so no real cluster is needed.

Run `go test ./...`, `go vet ./...`, and `gofmt` before proposing the PR.

## Docs

Update `README.md`:

- A "Configuration" section documenting `$HOME/.msctl/config.yaml`, the profile fields, and `defaultProfile`, with the example above.
- Document `--profile`/`-p` in usage.
- Note the precedence rules: flags/env override a profile's `gardenKubeconfig`; `-l`/`--field-selector` merge with (AND) the profile's selectors.

Follow the Kyma documentation guidelines for the README edits.

## Out of scope

- Any config field beyond `defaultProfile` and the four profile fields.
- Client-side selector validation or selector semantics beyond what the API server supports.
- A command to create, edit, or list profiles (`msctl config ...`). Users edit the YAML by hand for now.
- Per-profile overrides of non-selector settings such as `parallelism` or `raw`.
- OR/union semantics across selector entries.
