package runner

import (
	"bytes"
	"context"
	"io"
	"strings"
	"sync"
	"testing"
)

func TestRun_StreamsStdoutAndDefersFailedStderr(t *testing.T) {
	targets := []Target{
		{Shoot: "s1", Kubeconfig: "/tmp/s1"},
		{Shoot: "s2", Kubeconfig: "/tmp/s2"},
	}

	// Stub exec: s1 prints to stdout and succeeds; s2 writes to stderr and fails.
	exec := func(ctx context.Context, kubeconfig string, args []string, stdout *PrefixWriter, stderr io.Writer) error {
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

	r := &Runner{Parallelism: 2, Exec: exec, Out: syncOut}
	summary := r.Run(context.Background(), targets, []string{"get", "pods"})

	if summary.Succeeded != 1 || summary.Failed != 1 {
		t.Fatalf("summary = %+v, want 1 succeeded / 1 failed", summary)
	}

	// s1 stdout streams live.
	out := buf.String()
	if !strings.Contains(out, "s1> ok") {
		t.Fatalf("missing s1 stdout in live output %q", out)
	}
	// s2 failed: its stderr must NOT be streamed live.
	if strings.Contains(out, "boom") {
		t.Fatalf("failed shoot stderr leaked into live output %q", out)
	}

	// The failure is captured for end-of-run reporting.
	if len(summary.Failures) != 1 {
		t.Fatalf("got %d failures, want 1", len(summary.Failures))
	}
	f := summary.Failures[0]
	if f.Shoot != "s2" {
		t.Fatalf("failure shoot = %q, want s2", f.Shoot)
	}
	if !strings.Contains(string(f.Stderr), "boom") {
		t.Fatalf("captured stderr = %q, want to contain boom", f.Stderr)
	}
}

func TestRun_DropsStderrForSucceedingShoots(t *testing.T) {
	targets := []Target{{Shoot: "ok1", Kubeconfig: "/tmp/ok1"}}

	// Succeeds but also writes a warning to stderr.
	exec := func(ctx context.Context, kubeconfig string, args []string, stdout *PrefixWriter, stderr io.Writer) error {
		stderr.Write([]byte("just a warning\n"))
		stdout.Write([]byte("fine\n"))
		return nil
	}

	var buf bytes.Buffer
	r := &Runner{Parallelism: 1, Exec: exec, Out: &buf}
	summary := r.Run(context.Background(), targets, nil)

	if summary.Succeeded != 1 || summary.Failed != 0 {
		t.Fatalf("summary = %+v, want 1 succeeded / 0 failed", summary)
	}
	if len(summary.Failures) != 0 {
		t.Fatalf("got %d failures, want 0", len(summary.Failures))
	}
	// A succeeding shoot's stderr is dropped, not shown anywhere.
	if strings.Contains(buf.String(), "just a warning") {
		t.Fatalf("succeeding shoot stderr should be dropped, got %q", buf.String())
	}
}

func TestRun_RawOmitsPrefix(t *testing.T) {
	targets := []Target{
		{Shoot: "s1", Kubeconfig: "/tmp/s1"},
		{Shoot: "s2", Kubeconfig: "/tmp/s2"},
	}

	exec := func(ctx context.Context, kubeconfig string, args []string, stdout *PrefixWriter, stderr io.Writer) error {
		stdout.Write([]byte("hello\n"))
		return nil
	}

	var mu sync.Mutex
	var buf bytes.Buffer
	syncOut := &lockedWriter{mu: &mu, w: &buf}

	r := &Runner{Parallelism: 2, Exec: exec, Out: syncOut, Raw: true}
	summary := r.Run(context.Background(), targets, nil)

	if summary.Succeeded != 2 {
		t.Fatalf("summary = %+v, want 2 succeeded", summary)
	}
	out := buf.String()
	// No shoot prefix anywhere; kubectl output passes through verbatim.
	if strings.Contains(out, "> ") || strings.Contains(out, "s1") || strings.Contains(out, "s2") {
		t.Fatalf("raw output must not contain any shoot prefix, got %q", out)
	}
	if got, want := out, "hello\nhello\n"; got != want {
		t.Fatalf("raw output = %q, want %q", got, want)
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
