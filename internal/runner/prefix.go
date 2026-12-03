package runner

import (
	"bytes"
	"io"
	"sync"
)

// PrefixWriter prepends "[name] " to each complete line written through it.
// It is safe for concurrent use so stdout and stderr can share one underlying
// writer without interleaving mid-line.
type PrefixWriter struct {
	mu     sync.Mutex
	out    io.Writer
	prefix []byte
	buf    bytes.Buffer
}

func NewPrefixWriter(out io.Writer, name string) *PrefixWriter {
	return &PrefixWriter{
		out:    out,
		prefix: []byte("[" + name + "] "),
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
		if _, err := w.out.Write(w.prefix); err != nil {
			return n, err
		}
		if _, err := w.out.Write(line); err != nil {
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
	if _, err := w.out.Write(w.prefix); err != nil {
		return err
	}
	if _, err := w.out.Write(w.buf.Bytes()); err != nil {
		return err
	}
	w.buf.Reset()
	_, err := w.out.Write([]byte("\n"))
	return err
}
