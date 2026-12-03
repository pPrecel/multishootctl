package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sort"
	"sync"
)

// Target is one shoot to run kubectl against.
type Target struct {
	Shoot      string
	Kubeconfig string
}

// Failure is a shoot whose kubectl invocation exited non-zero, together with
// the stderr it produced. The stderr is captured rather than streamed live so
// it can be replayed at the end of the run, away from successful output.
type Failure struct {
	Shoot  string
	Stderr []byte
}

// Summary aggregates the outcome of a fan-out run.
type Summary struct {
	Succeeded int
	Failed    int
	Failures  []Failure
}

// ExecFunc runs one kubectl invocation. stdout is a live, prefixed writer;
// stderr is a per-shoot buffer whose contents are only shown if the shoot
// fails. It is a field so tests can stub it.
type ExecFunc func(ctx context.Context, kubeconfig string, args []string, stdout *PrefixWriter, stderr io.Writer) error

// Runner fans a kubectl command out across targets in bounded goroutines.
// A successful shoot's stdout and stderr stream live through Out and Err. A
// failed shoot's stderr is captured and returned in the Summary instead, so
// failures can be reported together at the end without interleaving with
// successful output. When Raw is true, stdout lines stream verbatim with no
// "shoot> " prefix.
type Runner struct {
	Parallelism int
	Exec        ExecFunc
	Out         io.Writer
	Err         io.Writer
	Raw         bool
}

type exitError struct{ code int }

func (e *exitError) Error() string { return fmt.Sprintf("kubectl exited with code %d", e.code) }

// DefaultExec runs the real kubectl binary. stdout streams live; stderr is
// captured into the provided writer. If kubectl cannot be started at all (for
// example it is not on PATH), the start error is written to stderr so it is
// surfaced in the end-of-run failure report.
func DefaultExec(ctx context.Context, kubeconfig string, args []string, stdout *PrefixWriter, stderr io.Writer) error {
	full := append([]string{"--kubeconfig", kubeconfig}, args...)
	cmd := exec.CommandContext(ctx, "kubectl", full...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		// The process never ran (or could not be reaped); kubectl wrote nothing.
		fmt.Fprintf(stderr, "%v\n", err)
	}
	return err
}

// Run executes args against every target and returns a summary. Each target's
// stdout and stderr are prefixed with its shoot name. One target's failure
// does not stop the others.
func (r *Runner) Run(ctx context.Context, targets []Target, args []string) Summary {
	parallelism := r.Parallelism
	if parallelism < 1 {
		parallelism = 1
	}

	sem := make(chan struct{}, parallelism)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var summary Summary

	// One mutex shared by every target's writers serializes line emission so
	// concurrent shoots never interleave output mid-line on a shared stream.
	var outMu sync.Mutex

	// Width of the longest shoot name, so every prefix pads to the same column
	// and output aligns across shoots.
	nameWidth := 0
	for _, t := range targets {
		if len(t.Shoot) > nameWidth {
			nameWidth = len(t.Shoot)
		}
	}

	for _, t := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func(t Target) {
			defer wg.Done()
			defer func() { <-sem }()

			stdout := NewPrefixWriter(r.Out, t.Shoot, nameWidth, &outMu, r.Raw)
			// Capture stderr per shoot. kubectl writes legitimate output here
			// even on success (for example "No resources found"), so on success
			// the capture is streamed live; on failure it is deferred to the
			// end-of-run report instead of interleaving with successful output.
			var stderr bytes.Buffer

			err := r.Exec(ctx, t.Kubeconfig, args, stdout, &stderr)
			_ = stdout.Flush()

			if err != nil {
				mu.Lock()
				summary.Failed++
				summary.Failures = append(summary.Failures, Failure{
					Shoot:  t.Shoot,
					Stderr: stderr.Bytes(),
				})
				mu.Unlock()
			} else {
				mu.Lock()
				summary.Succeeded++
				mu.Unlock()
				// Replay the successful shoot's stderr live, prefixed (or raw)
				// and serialized through the shared mutex like its stdout. Done
				// outside the summary lock; the PrefixWriter's own mutex orders
				// the stream writes.
				if stderr.Len() > 0 {
					ew := NewPrefixWriter(r.Err, t.Shoot, nameWidth, &outMu, r.Raw)
					_, _ = ew.Write(stderr.Bytes())
					_ = ew.Flush()
				}
			}
		}(t)
	}

	wg.Wait()

	// Stable order for the end-of-run report, independent of goroutine finish order.
	sort.Slice(summary.Failures, func(i, j int) bool {
		return summary.Failures[i].Shoot < summary.Failures[j].Shoot
	})
	return summary
}
