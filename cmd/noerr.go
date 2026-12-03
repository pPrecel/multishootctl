package cmd

import "io"

// shootErrWriter picks the writer that each shoot's kubectl stderr streams to.
// With --no-err the shoots' stderr is discarded; otherwise it streams to the
// real stderr. msctl's own diagnostics are written to stderr directly, not
// through this writer, so they are never suppressed.
func shootErrWriter(stderr io.Writer, noErr bool) io.Writer {
	if noErr {
		return io.Discard
	}
	return stderr
}
