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

// runFailed reports whether the fan-out outcome should make msctl exit non-zero.
// "failed" counts shoots whose kubectl exited non-zero; "skipped" counts shoots
// msctl could not build a kubeconfig for (for example a CA fetch failed).
// Without --no-err, any failed or skipped shoot is a failure. With --no-err,
// both are tolerated and this always returns false; only internal msctl errors
// (returned earlier in run) still cause a non-zero exit.
func runFailed(noErr bool, failed, skipped int) bool {
	if noErr {
		return false
	}
	return failed > 0 || skipped > 0
}
