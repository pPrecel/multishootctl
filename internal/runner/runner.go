package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
)

// Target is one shoot to run kubectl against.
type Target struct {
	Shoot      string
	Kubeconfig string
}

// Summary aggregates the outcome of a fan-out run.
type Summary struct {
	Succeeded int
	Failed    int
}

// ExecFunc runs one kubectl invocation. stdout and stderr are live, prefixed
// writers. It is a field so tests can stub it.
type ExecFunc func(ctx context.Context, kubeconfig string, args []string, stdout, stderr *PrefixWriter) error

// Runner fans a kubectl command out across targets in bounded goroutines. Each
// shoot's stdout and stderr stream live through Out and Err, prefixed with the
// shoot name and serialized per line so concurrent shoots never interleave
// mid-line. When Raw is true, stdout lines stream verbatim with no "[shoot] "
// prefix.
type Runner struct {
	Parallelism int
	Exec        ExecFunc
	Out         io.Writer
	Err         io.Writer
	Raw         bool
}

type exitError struct{ code int }

func (e *exitError) Error() string { return fmt.Sprintf("kubectl exited with code %d", e.code) }

// DefaultExec runs the real kubectl binary. stdout and stderr both stream live.
// If kubectl cannot be started at all (for example it is not on PATH), the
// start error is written to stderr so it is surfaced inline.
func DefaultExec(ctx context.Context, kubeconfig string, args []string, stdout, stderr *PrefixWriter) error {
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
// stdout and stderr are prefixed with its shoot name and streamed live. One
// target's failure does not stop the others.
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

	for _, t := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func(t Target) {
			defer wg.Done()
			defer func() { <-sem }()

			stdout := NewPrefixWriter(r.Out, t.Shoot, &outMu, r.Raw)
			// stderr streams live too: kubectl writes legitimate output here even
			// on success (for example "No resources found"), and errors on failure
			// should appear inline with the shoot that produced them.
			stderr := NewPrefixWriter(r.Err, t.Shoot, &outMu, r.Raw)

			err := r.Exec(ctx, t.Kubeconfig, args, stdout, stderr)
			_ = stdout.Flush()
			_ = stderr.Flush()

			mu.Lock()
			if err != nil {
				summary.Failed++
			} else {
				summary.Succeeded++
			}
			mu.Unlock()
		}(t)
	}

	wg.Wait()
	return summary
}
