# `--no-err` Flag Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a `--no-err` flag that suppresses every shoot's kubectl stderr (stdout still streams) and makes `msctl` exit 0 on kubectl failures and skips, while internal msctl errors still exit 1; and remove the per-run summary line entirely.

**Architecture:** All changes live in `cmd/root.go`. Two pure decisions are extracted into small testable helpers in a new `cmd/noerr.go` (mirroring the existing `cmd/resolve.go` + `cmd/resolve_test.go` pattern): which writer the runner's `Err` should use, and whether a non-nil error should be returned given the flag and the fan-out outcome. The `runner`/`prefix` packages are untouched — stderr suppression is achieved by handing the runner `io.Discard`.

**Tech Stack:** Go, `spf13/cobra`, standard `testing` (table-driven), `io.Discard`.

---

## File Structure

- **Create** `cmd/noerr.go` — two pure helpers: `shootErrWriter(stderr, noErr)` and `runFailed(noErr, failed, skipped int) bool`.
- **Create** `cmd/noerr_test.go` — table-driven tests for both helpers.
- **Modify** `cmd/root.go` — register the `--no-err` flag, thread `noErr` into `run()`, use the two helpers, and delete the summary line.
- **Modify** `README.md` — document the flag and note the summary line removal (handled under the user's `kyma-doc-guidelines` preference; see Task 5).

---

## Task 1: `shootErrWriter` helper (stderr suppression decision)

**Files:**
- Create: `cmd/noerr.go`
- Test: `cmd/noerr_test.go`

- [ ] **Step 1: Write the failing test**

Create `cmd/noerr_test.go`:

```go
package cmd

import (
	"bytes"
	"io"
	"testing"
)

func TestShootErrWriter(t *testing.T) {
	var buf bytes.Buffer

	t.Run("noErr false returns the real stderr", func(t *testing.T) {
		got := shootErrWriter(&buf, false)
		if got != io.Writer(&buf) {
			t.Fatalf("want the passed stderr writer, got %#v", got)
		}
	})

	t.Run("noErr true returns io.Discard", func(t *testing.T) {
		got := shootErrWriter(&buf, true)
		if got != io.Discard {
			t.Fatalf("want io.Discard, got %#v", got)
		}
	})
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./cmd/ -run TestShootErrWriter -v`
Expected: FAIL — `undefined: shootErrWriter`.

- [ ] **Step 3: Write minimal implementation**

Create `cmd/noerr.go`:

```go
package cmd

import "io"

// shootErrWriter picks the writer that each shoot's kubectl stderr streams to.
// With --no-err the shoots' stderr is discarded; otherwise it streams to the
// real stderr. msctl's own diagnostics are written to stderr directly, not
// through this writer, so they are never suppressed.
func shootErrWriter(stderr io.Writer, noErr bool) io.Writer {
	if noErr {
		return io.Discard
	}
	return stderr
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./cmd/ -run TestShootErrWriter -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add cmd/noerr.go cmd/noerr_test.go
git commit -m "feat(cmd): add shootErrWriter to suppress shoot stderr under --no-err"
```

---

## Task 2: `runFailed` helper (exit-code decision)

**Files:**
- Modify: `cmd/noerr.go`
- Test: `cmd/noerr_test.go`

- [ ] **Step 1: Write the failing test**

Append to `cmd/noerr_test.go`:

```go
func TestRunFailed(t *testing.T) {
	tests := []struct {
		name    string
		noErr   bool
		failed  int
		skipped int
		want    bool
	}{
		{"default clean run", false, 0, 0, false},
		{"default with failures", false, 2, 0, true},
		{"default with skips", false, 0, 1, true},
		{"default failures and skips", false, 1, 1, true},
		{"no-err clean run", true, 0, 0, false},
		{"no-err with failures", true, 3, 0, false},
		{"no-err with skips", true, 0, 2, false},
		{"no-err failures and skips", true, 2, 2, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := runFailed(tt.noErr, tt.failed, tt.skipped); got != tt.want {
				t.Fatalf("runFailed(%v, %d, %d) = %v, want %v",
					tt.noErr, tt.failed, tt.skipped, got, tt.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./cmd/ -run TestRunFailed -v`
Expected: FAIL — `undefined: runFailed`.

- [ ] **Step 3: Write minimal implementation**

Append to `cmd/noerr.go`:

```go
// runFailed reports whether the fan-out outcome should make msctl exit non-zero.
// Without --no-err, any failed or skipped shoot is a failure. With --no-err,
// kubectl failures and skips are tolerated and this always returns false; only
// internal msctl errors (returned earlier in run) still cause a non-zero exit.
func runFailed(noErr bool, failed, skipped int) bool {
	if noErr {
		return false
	}
	return failed > 0 || skipped > 0
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./cmd/ -run TestRunFailed -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add cmd/noerr.go cmd/noerr_test.go
git commit -m "feat(cmd): add runFailed to tolerate kubectl failures under --no-err"
```

---

## Task 3: Wire the flag into `run()` and delete the summary line

**Files:**
- Modify: `cmd/root.go`

This task has no new unit test of its own — Tasks 1 and 2 cover the two decisions, the runner package already covers stderr-writer behavior, and `run()` wires un-stubbed `garden.Load`/`DefaultExec`/filesystem so it is verified by `go build` + `go vet` + the existing suite. The step wires the tested helpers in.

- [ ] **Step 1: Add the `noErr` variable and flag registration**

In `cmd/root.go`, inside `NewRootCommand`, add `var noErr bool` next to the other flag vars (after `var profile string`, line ~21):

```go
	var profile string
	var noErr bool
```

Register the flag next to the others (after the `--profile` registration, line ~62):

```go
	cmd.Flags().BoolVar(&noErr, "no-err", false, "suppress shoots' stderr and exit 0 on kubectl failures; internal msctl errors still fail")
```

- [ ] **Step 2: Pass `noErr` through the `RunE` call to `run`**

Change the `run(...)` call in `RunE` (currently line ~53) to pass `noErr` as the final argument:

```go
			return run(cmd.Context(), kc, parallelism, raw, labelSelector, fieldSelector, args, noErr, cmd.OutOrStdout(), cmd.ErrOrStderr())
```

- [ ] **Step 3: Update the `run` signature**

Change the `run` function signature (currently line ~67) to accept `noErr` before the writers:

```go
func run(ctx context.Context, kubeconfig string, parallelism int, raw bool, selector, fieldSelector string, args []string, noErr bool, stdout, stderr io.Writer) error {
```

- [ ] **Step 4: Use `shootErrWriter` for the runner's `Err`**

Change the `Runner` construction (currently lines ~114-120) so `Err` comes from the helper:

```go
	r := &runner.Runner{
		Parallelism: parallelism,
		Exec:        runner.DefaultExec,
		Out:         stdout,
		Err:         shootErrWriter(stderr, noErr),
		Raw:         raw,
	}
	summary := r.Run(ctx, targets, args)
```

- [ ] **Step 5: Delete the summary line and gate the exit error**

Replace the summary `Fprintf` and the final return block (currently lines ~122-129):

```go
	summary := r.Run(ctx, targets, args)

	fmt.Fprintf(stderr, "\nshoots: %d succeeded, %d failed, %d skipped\n",
		summary.Succeeded, summary.Failed, skipped)

	if summary.Failed > 0 || skipped > 0 {
		return fmt.Errorf("%d shoots failed, %d skipped", summary.Failed, skipped)
	}
	return nil
```

with:

```go
	summary := r.Run(ctx, targets, args)

	if runFailed(noErr, summary.Failed, skipped) {
		return fmt.Errorf("%d shoots failed, %d skipped", summary.Failed, skipped)
	}
	return nil
```

- [ ] **Step 6: Verify it builds and vets, and the full suite passes**

Run: `go build ./... && go vet ./... && go test ./...`
Expected: build succeeds, vet is clean, all tests PASS. (If `go vet` flags `fmt` as unused — it is still used by the error/skipping messages, so it should remain imported; do not remove it.)

- [ ] **Step 7: Manual smoke check of the flag wiring**

Run: `go run . --help`
Expected: output lists `--no-err` with its description, and no longer promises a summary line anywhere.

- [ ] **Step 8: Commit**

```bash
git add cmd/root.go
git commit -m "feat(cmd): add --no-err flag and remove the per-run summary line"
```

---

## Task 4: Confirm the summary-line removal is complete

**Files:**
- (verification only)

- [ ] **Step 1: Grep for any remaining summary references**

Run: `git grep -n "succeeded" -- '*.go'`
Expected: no match in `cmd/root.go` (the only remaining matches, if any, are the `Summary`/`Succeeded` struct field in `internal/runner/`, which stays — the runner still counts outcomes; only the printed line is gone).

Run: `git grep -n "shoots: " -- '*.go'`
Expected: no matches.

- [ ] **Step 2: No commit** (verification task; proceed only if the greps are clean).

---

## Task 5: Documentation

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Invoke the doc-guidelines skill first (user preference)**

Before editing `README.md`, invoke the `kyma-doc-guidelines` skill and follow it (required by the user's global instructions for any `.md` docs).

- [ ] **Step 2: Read the current README flag documentation**

Run: `git grep -n -- "--raw\|--selector\|--field-selector\|parallelism" README.md`
Then read the surrounding flags section so the new entry matches the existing format exactly.

- [ ] **Step 3: Document `--no-err`**

Add a `--no-err` entry alongside the other flags, describing: suppresses every shoot's kubectl stderr (stdout still streams, prefixed or `--raw` verbatim); exits 0 even when shoots' kubectl exit non-zero or are skipped; internal msctl errors (bad garden kubeconfig, shoot listing, file write) still exit 1; msctl's own `skipping <shoot>` and `no shoots matched` diagnostics still print to stderr.

- [ ] **Step 4: Remove any README mention of the summary line**

Run: `git grep -n "succeeded\|shoots:" README.md`
If the README documents the `shoots: X succeeded, Y failed, Z skipped` summary line, remove that mention, since the line no longer exists.

- [ ] **Step 5: Commit**

```bash
git add README.md
git commit -m "docs: document --no-err flag and drop summary-line mention"
```

---

## Self-Review Notes

- **Spec coverage:** stderr suppression (Task 1 + Task 3 step 4), stdout unchanged (no code touches stdout; runner untouched), exit 0 on kubectl failures/skips (Task 2 + Task 3 step 5), internal errors still exit 1 (early returns in `run` untouched — Task 2 test `no-err` cases confirm the gate never fires on kubectl outcomes), msctl diagnostics still on stderr (Task 1 writes only the runner's `Err` to `io.Discard`, leaving the direct `fmt.Fprintf(stderr, ...)` calls alone), summary removed in all modes (Task 3 step 5 + Task 4), `--raw` composition (Task 3 leaves `Raw` wiring intact), docs (Task 5).
- **Placeholder scan:** none — every code step shows full code and exact commands.
- **Type consistency:** helper names `shootErrWriter(io.Writer, bool) io.Writer` and `runFailed(bool, int, int) bool` are used identically in their tests (Tasks 1, 2) and in `run()` (Task 3). The `run` signature adds `noErr bool` before `stdout, stderr io.Writer` consistently in the definition (step 3) and the call site (step 2).
