package runner

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
)

func TestRun_PrefixesOutputPerTargetAndCountsFailures(t *testing.T) {
	targets := []Target{
		{Shoot: "s1", Kubeconfig: "/tmp/s1"},
		{Shoot: "s2", Kubeconfig: "/tmp/s2"},
	}

	// Stub exec: echo for s1, fail for s2.
	exec := func(ctx context.Context, kubeconfig string, args []string, stdout, stderr *PrefixWriter) error {
		if strings.HasSuffix(kubeconfig, "s2") {
			stderr.Write([]byte("boom\n"))
			return &exitError{code: 1}
		}
		stdout.Write([]byte("ok\n"))
		return nil
	}

	var mu sync.Mutex
	var buf bytes.Buffer
	syncOut := &lockedWriter{mu: &mu, w: &buf}

	r := &Runner{Parallelism: 2, Exec: exec, Out: syncOut, Err: syncOut}
	summary := r.Run(context.Background(), targets, []string{"get", "pods"})

	if summary.Succeeded != 1 || summary.Failed != 1 {
		t.Fatalf("summary = %+v, want 1 succeeded / 1 failed", summary)
	}
	out := buf.String()
	if !strings.Contains(out, "[s1] ok") {
		t.Fatalf("missing s1 output in %q", out)
	}
	if !strings.Contains(out, "[s2] boom") {
		t.Fatalf("missing s2 error in %q", out)
	}
}

// lockedWriter serializes concurrent writes in the test.
type lockedWriter struct {
	mu *sync.Mutex
	w  *bytes.Buffer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}
