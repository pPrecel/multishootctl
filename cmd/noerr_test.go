package cmd

import (
	"bytes"
	"io"
	"testing"
)

func TestShootErrWriter(t *testing.T) {
	var buf bytes.Buffer

	t.Run("noErr false returns the real stderr", func(t *testing.T) {
		got := shootErrWriter(&buf, false)
		if got != io.Writer(&buf) {
			t.Fatalf("want the passed stderr writer, got %#v", got)
		}
	})

	t.Run("noErr true returns io.Discard", func(t *testing.T) {
		got := shootErrWriter(&buf, true)
		if got != io.Discard {
			t.Fatalf("want io.Discard, got %#v", got)
		}
	})
}
