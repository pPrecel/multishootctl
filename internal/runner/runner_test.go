package runner

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
)

func TestRun_StreamsAllStderrLive(t *testing.T) {
	targets := []Target{
		{Shoot: "s1", Kubeconfig: "/tmp/s1"},
		{Shoot: "s2", Kubeconfig: "/tmp/s2"},
	}

	// s1 succeeds but writes to stderr (like kubectl "No resources found").
	// s2 writes to stderr and fails. Both stderr streams must appear live.
	exec := func(ctx context.Context, kubeconfig string, args []string, stdout, stderr *PrefixWriter) error {
		if strings.HasSuffix(kubeconfig, "s2") {
			stderr.Write([]byte("boom\n"))
			return &exitError{code: 1}
		}
		stdout.Write([]byte("ok\n"))
		stderr.Write([]byte("No resources found in default namespace.\n"))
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
	// s1 (success): both stdout and stderr stream live, prefixed.
	if !strings.Contains(out, "[s1] ok") {
		t.Fatalf("missing s1 stdout in live output %q", out)
	}
	if !strings.Contains(out, "[s1] No resources found") {
		t.Fatalf("successful shoot stderr should stream live, missing in %q", out)
	}
	// s2 (failure): its stderr must also stream live now, prefixed.
	if !strings.Contains(out, "[s2] boom") {
		t.Fatalf("failed shoot stderr should stream live, missing in %q", out)
	}
}

func TestRun_FailedShootStderrStreamsLiveAndSummaryCounts(t *testing.T) {
	targets := []Target{{Shoot: "bad", Kubeconfig: "/tmp/bad"}}

	exec := func(ctx context.Context, kubeconfig string, args []string, stdout, stderr *PrefixWriter) error {
		stderr.Write([]byte("error: nope\n"))
		return &exitError{code: 1}
	}

	var buf bytes.Buffer
	r := &Runner{Parallelism: 1, Exec: exec, Out: &buf, Err: &buf}
	summary := r.Run(context.Background(), targets, nil)

	if summary.Succeeded != 0 || summary.Failed != 1 {
		t.Fatalf("summary = %+v, want 0 succeeded / 1 failed", summary)
	}
	if got, want := buf.String(), "[bad] error: nope\n"; got != want {
		t.Fatalf("failed shoot stderr should stream live, got %q want %q", got, want)
	}
}

func TestRun_RawOmitsPrefix(t *testing.T) {
	targets := []Target{
		{Shoot: "s1", Kubeconfig: "/tmp/s1"},
		{Shoot: "s2", Kubeconfig: "/tmp/s2"},
	}

	exec := func(ctx context.Context, kubeconfig string, args []string, stdout, stderr *PrefixWriter) error {
		stdout.Write([]byte("hello\n"))
		return nil
	}

	var mu sync.Mutex
	var buf bytes.Buffer
	syncOut := &lockedWriter{mu: &mu, w: &buf}

	r := &Runner{Parallelism: 2, Exec: exec, Out: syncOut, Err: syncOut, Raw: true}
	summary := r.Run(context.Background(), targets, nil)

	if summary.Succeeded != 2 {
		t.Fatalf("summary = %+v, want 2 succeeded", summary)
	}
	out := buf.String()
	// No shoot prefix anywhere; kubectl output passes through verbatim.
	if strings.Contains(out, "[s1]") || strings.Contains(out, "[s2]") {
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
