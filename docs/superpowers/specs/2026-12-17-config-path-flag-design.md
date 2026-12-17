# Design: `--config` flag

## Problem

`config.Load()` always reads `$HOME/.msctl/config.yaml` through the hardcoded `rootDir()`. A user who keeps profiles elsewhere — a repository-local config, a shared file, or a test fixture — has no way to point `msctl` at a different config file.

## Goal

Let the user specify the config file path, defaulting to today's `$HOME/.msctl/config.yaml`. Precedence mirrors the existing `--kubeconfig` / `MSCTL_GARDEN_KUBECONFIG` pattern already in `cmd/root.go`:

`--config` flag → `MSCTL_CONFIG` env var → `$HOME/.msctl/config.yaml` default.

## Scope

The flag affects **only where `config.yaml` is read from**. Generated per-shoot kubeconfigs still live under `$HOME/.msctl/<project>/` through the unchanged `rootDir()`. This keeps the change isolated to config loading and leaves the on-disk kubeconfig layout untouched.

## Behavior

### Default (flag and env absent) — unchanged

`msctl` reads `$HOME/.msctl/config.yaml`. A missing file yields an empty config and no error, exactly as today.

### With `MSCTL_CONFIG` set

`msctl` reads the path in `MSCTL_CONFIG` instead of the default.

### With `--config`

`msctl` reads the path given to `--config`, overriding both `MSCTL_CONFIG` and the default.

A missing file at an explicitly supplied path (flag or env) still yields an empty config and no error — the same semantics as a missing default file, so pointing at a not-yet-created file behaves like the default. A malformed or invalid file at any path still returns an error naming that path.

## Architecture and components

1. **`internal/config/config.go`** — add `LoadFrom(path string) (*Config, error)` holding the current `Load()` body minus the `Path()` call: read, parse, validate, and name `path` in every error. Reduce `Load()` to a thin wrapper that resolves the default path through `Path()` and calls `LoadFrom`, so existing callers and tests stay unchanged.

2. **`cmd/root.go`** — add `var configPath string` and register `--config` with an empty default and help text naming `MSCTL_CONFIG` and the `$HOME/.msctl/config.yaml` default. Add an unexported `resolveConfigPath(flag, env string) (string, error)` helper that returns `flag` when non-empty, else `env` when non-empty, else the default from `config.Path()`. In `RunE`, call `resolveConfigPath(configPath, os.Getenv("MSCTL_CONFIG"))` and pass the result to `config.LoadFrom`.

## Error handling

Unchanged in kind. A malformed file still produces `parsing config %q`; an invalid file still produces `invalid config %q`; a missing file still yields an empty config. The only difference is that the path named in these messages is now the resolved path rather than always the default.

## Testing

Table-driven tests in the existing style.

- **`config` package:** `LoadFrom` reads a valid config from a temp path; a missing temp path yields an empty config and no error; a malformed temp file returns an error naming that path.
- **`cmd` package:** `resolveConfigPath` precedence — flag beats env, env beats default, and the default comes from `config.Path()` when both are empty. Testing the helper directly keeps the precedence logic unit-testable without touching `$HOME`.

## Out of scope

- No change to the shoot-kubeconfig storage location (`rootDir()` and `paths.go` stay as they are).
- No change to profile semantics or the config schema.
- No short flag alias — `--config` only, no `-c`.
