package runner

import (
	"context"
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

func (e *exitError) Error() string { return "kubectl exited non-zero" }

// DefaultExec runs the real kubectl binary.
func DefaultExec(ctx context.Context, kubeconfig string, args []string, stdout, stderr *PrefixWriter) error {
	full := append([]string{"--kubeconfig", kubeconfig}, args...)
	cmd := exec.CommandContext(ctx, "kubectl", full...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}

// Run executes args against every target and returns a summary. Each target's
// stdout and stderr are prefixed with its shoot name. One target's failure
// does not stop the others.
func (r *Runner) Run(ctx context.Context, targets []Target, args []string) Summary {
	if r.Parallelism < 1 {
		r.Parallelism = 1
	}

	sem := make(chan struct{}, r.Parallelism)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var summary Summary

	for _, t := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func(t Target) {
			defer wg.Done()
			defer func() { <-sem }()

			stdout := NewPrefixWriter(r.Out, t.Shoot)
			stderr := NewPrefixWriter(r.Err, t.Shoot)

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
