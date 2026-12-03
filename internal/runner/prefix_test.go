package runner

import (
	"bytes"
	"testing"
)

func TestPrefixWriter_PrefixesEachLine(t *testing.T) {
	var buf bytes.Buffer
	w := NewPrefixWriter(&buf, "dev-tower")

	if _, err := w.Write([]byte("line one\nline two\n")); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}

	got := buf.String()
	want := "[dev-tower] line one\n[dev-tower] line two\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPrefixWriter_BuffersPartialLineAcrossWrites(t *testing.T) {
	var buf bytes.Buffer
	w := NewPrefixWriter(&buf, "s1")

	if _, err := w.Write([]byte("par")); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	if got := buf.String(); got != "" {
		t.Fatalf("partial line should not flush yet, got %q", got)
	}
	if _, err := w.Write([]byte("tial\n")); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	if got, want := buf.String(), "[s1] partial\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPrefixWriter_FlushEmitsTrailingPartialLine(t *testing.T) {
	var buf bytes.Buffer
	w := NewPrefixWriter(&buf, "s1")

	if _, err := w.Write([]byte("no newline")); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	if err := w.Flush(); err != nil {
		t.Fatalf("Flush returned error: %v", err)
	}
	if got, want := buf.String(), "[s1] no newline\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
