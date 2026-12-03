package runner

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
)

func TestShootPrefix_AlignedMarkerBeforeContent(t *testing.T) {
	// width is the longest shoot name; the name is padded so the ">" marker
	// aligns in a column and sits one space before the content.
	const width = 12 // len("dcp9-bwk1-eu")

	short := shootPrefix("dev-tower", width) // 9 chars
	long := shootPrefix("dcp9-bwk1-eu", width)

	if got, want := string(short), "dev-tower   > "; got != want {
		t.Fatalf("short prefix = %q, want %q", got, want)
	}
	if got, want := string(long), "dcp9-bwk1-eu> "; got != want {
		t.Fatalf("long prefix = %q, want %q", got, want)
	}
	if len(short) != len(long) {
		t.Fatalf("prefixes not aligned: %d vs %d", len(short), len(long))
	}
}

func TestPrefixWriter_PrefixesEachLine(t *testing.T) {
	var buf bytes.Buffer
	w := NewPrefixWriter(&buf, "dev-tower", len("dev-tower"), nil, false)

	if _, err := w.Write([]byte("line one\nline two\n")); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}

	got := buf.String()
	want := "dev-tower> line one\ndev-tower> line two\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPrefixWriter_RawPassesLinesThroughVerbatim(t *testing.T) {
	var buf bytes.Buffer
	// In raw mode the name and width are ignored: no prefix is prepended.
	w := NewPrefixWriter(&buf, "dev-tower", len("dev-tower"), nil, true)

	if _, err := w.Write([]byte("line one\nline two\n")); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}

	if got, want := buf.String(), "line one\nline two\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPrefixWriter_BuffersPartialLineAcrossWrites(t *testing.T) {
	var buf bytes.Buffer
	w := NewPrefixWriter(&buf, "s1", len("s1"), nil, false)

	if _, err := w.Write([]byte("par")); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	if got := buf.String(); got != "" {
		t.Fatalf("partial line should not flush yet, got %q", got)
	}
	if _, err := w.Write([]byte("tial\n")); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	if got, want := buf.String(), "s1> partial\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPrefixWriter_FlushEmitsTrailingPartialLine(t *testing.T) {
	var buf bytes.Buffer
	w := NewPrefixWriter(&buf, "s1", len("s1"), nil, false)

	if _, err := w.Write([]byte("no newline")); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	if err := w.Flush(); err != nil {
		t.Fatalf("Flush returned error: %v", err)
	}
	if got, want := buf.String(), "s1> no newline\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPrefixWriter_PadsToWidthForAlignment(t *testing.T) {
	var buf bytes.Buffer
	// A name shorter than width is padded so the ">" marker aligns at the width
	// column, one space before the content.
	w := NewPrefixWriter(&buf, "s1", 12, nil, false)

	if _, err := w.Write([]byte("x\n")); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	if got, want := buf.String(), "s1          > x\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// Writers that share a mutex must never interleave a line mid-way, even when
// writing concurrently to one unsynchronized underlying writer. Every emitted
// line must be exactly "sN> payloadN\n" with no other prefix spliced in.
func TestPrefixWriter_SharedMutexPreventsInterleaving(t *testing.T) {
	var buf bytes.Buffer // deliberately NOT synchronized itself
	var mu sync.Mutex

	const writers = 8
	const linesEach = 200

	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			name := fmt.Sprintf("s%d", id)
			w := NewPrefixWriter(&buf, name, len(name), &mu, false)
			payload := fmt.Sprintf("payload%d", id)
			for j := 0; j < linesEach; j++ {
				// Two writes per line: prefix+line must still emit atomically.
				w.Write([]byte(payload))
				w.Write([]byte("\n"))
			}
		}(i)
	}
	wg.Wait()

	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != writers*linesEach {
		t.Fatalf("got %d lines, want %d", len(lines), writers*linesEach)
	}
	// Each line is "sN> payloadN" and the id in the marker must match the payload.
	re := regexp.MustCompile(`^s([0-9]+)> payload([0-9]+)$`)
	for _, ln := range lines {
		m := re.FindStringSubmatch(ln)
		if m == nil {
			t.Fatalf("interleaved/garbled line: %q", ln)
		}
		if m[1] != m[2] {
			t.Fatalf("prefix/payload mismatch (interleaving): %q", ln)
		}
	}
}
