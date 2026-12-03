# Design: `--no-err` flag

## Problem

When `msctl` fans a `kubectl` command across many shoots, some shoots routinely fail for reasons the caller does not care about in a given run (the resource does not exist there, RBAC denies it, the cluster is unreachable). Today every failed shoot streams its `kubectl` stderr inline and makes `msctl` exit non-zero. A user who only wants the successful stdout — and wants `msctl` to succeed as long as `msctl` itself worked — has no way to get it.

## Goal

Add a `--no-err` flag that:

1. Suppresses the fanned-out `kubectl` **stderr** stream from every shoot, streaming **stdout only**.
2. Makes `msctl` **exit 0** whenever no *internal* `msctl` error occurred, regardless of how many shoots' `kubectl` invocations exited non-zero or how many shoots were skipped.

"Internal `msctl` error" means a failure in `msctl`'s own work, not a `kubectl` exit code: loading the garden kubeconfig, resolving the profile/config, listing shoots, creating the project dir, or writing a shoot kubeconfig file. Those still return an error and exit 1 even under `--no-err`.

## Behavior

### Default (flag absent) — unchanged except the summary line

- stdout and stderr both stream live, prefixed with `[shoot] ` (or verbatim under `--raw`).
- A shoot whose `kubectl` exits non-zero is counted as failed; any skipped shoot is counted as skipped.
- If any shoot failed or was skipped, `msctl` returns an error and exits 1.

### With `--no-err`

- **stdout** streams exactly as it does today (prefixed, or verbatim under `--raw`). `--no-err` does not change stdout.
- **kubectl stderr** from every shoot is discarded — nothing from the shoots' stderr stream reaches the terminal, on success or failure.
- `msctl` **exits 0** as long as no internal error occurred. Shoot `kubectl` failures and skipped shoots do not affect the exit code.
- **`msctl`'s own diagnostics still print to real stderr.** These are not `kubectl` output:
  - `skipping <shoot>: <reason>` emitted while building each shoot's kubeconfig.
  - `no shoots matched the given selector`.
  - Internal errors returned from `run` (surfaced by `main`, exit 1).

`--no-err` composes with `--raw`: `--raw` controls stdout prefixing; `--no-err` controls stderr suppression and exit code. They are independent.

### Summary line — removed entirely (all modes)

The line `shoots: X succeeded, Y failed, Z skipped` (currently `cmd/root.go:123`) is removed from the tool completely. It no longer prints with or without `--no-err`.

## Implementation

All changes are in `cmd/root.go`. The `runner` and `prefix` packages are untouched: the runner already writes shoot stderr to its `Err` field, so suppression is achieved by giving it `io.Discard`.

1. **Flag + plumbing.** Add `var noErr bool`; register `cmd.Flags().BoolVar(&noErr, "no-err", false, "suppress shoots' stderr and exit 0 on kubectl failures; internal msctl errors still fail")`. Add a `noErr bool` parameter to `run(...)` and pass it through from `RunE`.

2. **Suppress shoot stderr.** In `run`, the `Runner.Err` is currently `stderr`. When `noErr` is true, set it to `io.Discard` instead. `msctl`'s own `fmt.Fprintf(stderr, "skipping ...")` and `no shoots matched` calls keep writing to the real `stderr` parameter, so they are unaffected.

   Note: the runner wraps `Runner.Err` in a `PrefixWriter`; a `PrefixWriter` over `io.Discard` discards correctly, so no special-casing is needed beyond choosing the writer.

3. **Remove the summary line.** Delete the `fmt.Fprintf(stderr, "\nshoots: ...")` block unconditionally.

4. **Exit code.** Replace the final return:

   ```go
   if !noErr && (summary.Failed > 0 || skipped > 0) {
       return fmt.Errorf("%d shoots failed, %d skipped", summary.Failed, skipped)
   }
   return nil
   ```

   With `--no-err`, `Failed`/`skipped` never produce an error; the only non-nil returns left in `run` are the internal errors (garden load, ensure-dir, list-shoots, shoot-kubeconfig-path, file-write), which already `return err` early and are unaffected by the flag.

## Testing

Table-driven tests in `cmd` (matching the existing test style), using a stub `ExecFunc` via the runner and capturing `stdout`/`stderr` buffers. Where `run`'s signature or seams make direct testing awkward, test at the narrowest seam that exercises the behavior.

- **stderr suppressed under `--no-err`:** a stub that writes to both streams and exits non-zero → stdout buffer contains the stdout text; stderr buffer contains none of the shoot's stderr text.
- **stdout preserved under `--no-err`:** successful and failing shoots both have their stdout present.
- **exit 0 under `--no-err` with failures:** a mix of failing and skipped shoots → `run` returns nil.
- **exit 1 under `--no-err` on internal error:** e.g. garden load failure → `run` returns the error (flag does not mask internal errors).
- **default still exits 1:** without the flag, a failed shoot → `run` returns an error (regression guard).
- **summary line gone:** no `shoots: ... succeeded` text appears in either stream, in either mode.

## Out of scope

- No change to stdout formatting or the `--raw` behavior.
- No per-shoot selective suppression (all-or-nothing on the stderr stream).
- No new exit-code taxonomy; still 0 (success/internal-ok) or 1 (internal error).
