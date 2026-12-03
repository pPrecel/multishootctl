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

// ExecFunc runs one kubectl invocation. It is a field so tests can stub it.
type ExecFunc func(ctx context.Context, kubeconfig string, args []string, stdout, stderr *PrefixWriter) error

// Runner fans a kubectl command out across targets in bounded goroutines.
type Runner struct {
	Parallelism int
	Exec        ExecFunc
	Out         io.Writer
	Err         io.Writer
}

type exitError struct{ code int }

func (e *exitError) Error() string { return fmt.Sprintf("kubectl exited with code %d", e.code) }

// DefaultExec runs the real kubectl binary. If kubectl cannot be started at all
// (for example it is not on PATH), the start error is written to the prefixed
// stderr so the user sees a per-shoot reason rather than only a bare failure
// count.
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

			stdout := NewPrefixWriter(r.Out, t.Shoot, nameWidth, &outMu)
			stderr := NewPrefixWriter(r.Err, t.Shoot, nameWidth, &outMu)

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
