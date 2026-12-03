package runner

import (
	"bytes"
	"io"
	"strings"
	"sync"
)

// PrefixWriter prepends "name> " to each complete line written through it and
// emits each line to the underlying writer in a single Write call. The marker
// ">" sits directly after the shoot name; the prefix is right-padded to a
// common width so that content aligns across shoots with names of different
// lengths.
//
// All PrefixWriters that share one underlying writer (for example several
// shoots writing to os.Stdout) must be constructed with the same *sync.Mutex,
// so their line emissions are serialized and never interleave mid-line. Pass a
// nil mutex for a standalone writer; a private one is created automatically.
type PrefixWriter struct {
	mu     *sync.Mutex // guards out across all writers that share it
	out    io.Writer
	prefix []byte
	buf    bytes.Buffer // accumulates a partial (not yet newline-terminated) line
}

// shootPrefix builds the per-line prefix for a shoot: the name, the marker ">",
// then padding so every prefix reaches the same width. width is the longest
// shoot name in the run; the content column therefore starts at width+len("> ").
func shootPrefix(name string, width int) []byte {
	marker := name + ">"
	return []byte(marker + strings.Repeat(" ", width+2-len(marker)))
}

// NewPrefixWriter returns a PrefixWriter that writes to out, prefixing each line
// with "name> " padded so content aligns at column width+len("> "). width is the
// longest shoot name across the run (pass len(name) when there is only one). If
// mu is nil, the writer gets its own mutex; pass a shared mu to serialize output
// across writers that target the same underlying writer.
func NewPrefixWriter(out io.Writer, name string, width int, mu *sync.Mutex) *PrefixWriter {
	if mu == nil {
		mu = &sync.Mutex{}
	}
	return &PrefixWriter{
		mu:     mu,
		out:    out,
		prefix: shootPrefix(name, width),
	}
}

func (w *PrefixWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	n := len(p)
	w.buf.Write(p)

	for {
		line, err := w.buf.ReadBytes('\n')
		if err != nil {
			// No newline yet: keep the remainder buffered.
			w.buf.Reset()
			w.buf.Write(line)
			break
		}
		if err := w.emit(line); err != nil {
			return n, err
		}
	}
	return n, nil
}

// Flush emits any buffered partial line, terminated with a newline.
func (w *PrefixWriter) Flush() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.buf.Len() == 0 {
		return nil
	}
	line := append(w.buf.Bytes(), '\n')
	w.buf.Reset()
	return w.emit(line)
}

// emit writes one prefixed line to out in a single Write call so that writers
// sharing the mutex never splice their prefixes into each other's lines. The
// caller must hold w.mu.
func (w *PrefixWriter) emit(line []byte) error {
	out := make([]byte, 0, len(w.prefix)+len(line))
	out = append(out, w.prefix...)
	out = append(out, line...)
	_, err := w.out.Write(out)
	return err
}
