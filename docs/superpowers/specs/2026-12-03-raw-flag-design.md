# Design: `--raw` flag to disable the output prefix

## Problem

`msctl` prefixes every stdout line with `shoot> ` (the shoot name padded to a common width, then `> `). This is helpful for reading interleaved output from many shoots, but it corrupts machine-readable output: `msctl -- get pods -o json` emits lines like `my-shoot> {` that no downstream parser (`jq`, etc.) can consume. Users need a way to turn the prefix off and get kubectl's output verbatim.

## Goal

Add a `--raw` boolean flag. When set, stdout lines pass through verbatim with no `shoot> ` prefix.

## Behavior

- `--raw` disables **only** the per-line stdout prefix.
- Multiple shoots stay line-serialized: the shared mutex in `PrefixWriter` is preserved, so lines from concurrent shoots never interleave mid-line. With `--parallelism > 1` the relative order of whole lines across shoots is still nondeterministic; `--raw` does not change that.
- The flag does **not** alter anything on stderr: the deferred end-of-run failure report and the `shoots: N succeeded, N failed, N skipped` summary are unchanged. They already go to stderr, so they stay out of a piped stdout regardless.
- Default is `false` (prefix on), preserving current behavior.

## Changes

### `internal/runner/prefix.go`

`NewPrefixWriter` gains a way to produce a no-prefix writer. The cleanest fit for the existing `emit` (which prepends `w.prefix` then the line) is a nil/empty prefix: with an empty prefix, `emit` already writes the line verbatim. Thread a `raw bool` parameter through `NewPrefixWriter`; when `raw` is true, set `prefix` to nil and skip `shootPrefix`.

### `internal/runner/runner.go`

- Add a `Raw bool` field to `Runner`.
- Pass `r.Raw` when constructing each per-shoot `PrefixWriter`.
- When `Raw` is true, the `nameWidth` computation is unused but harmless; leave it, or guard it — implementer's choice, no behavioral impact.

### `cmd/root.go`

- Add `var raw bool`.
- Register: `cmd.Flags().BoolVar(&raw, "raw", false, "disable the 'shoot> ' line prefix; stream kubectl output verbatim")`.
- Thread `raw` into `run(...)` and set it on the `Runner`.

## Testing (TDD)

1. **Runner, raw mode** — with `Raw: true`, assert output contains the line content but **not** the `shoot> ` prefix, and that two shoots' lines are never spliced mid-line.
2. **Runner, default mode** — existing tests continue to assert the prefix is present (regression guard).
3. **PrefixWriter, raw** — a writer constructed with `raw == true` passes multi-line input through byte-for-byte unchanged.

## Out of scope

- Suppressing the stderr summary or failure report.
- Any change to parallelism or ordering semantics.
- A short alias (e.g. `-r`); can be added later if wanted.
