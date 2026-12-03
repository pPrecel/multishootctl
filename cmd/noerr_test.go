package cmd

import (
	"bytes"
	"io"
	"testing"
)

func TestRunFailed(t *testing.T) {
	tests := []struct {
		name    string
		noErr   bool
		failed  int
		skipped int
		want    bool
	}{
		{"default clean run", false, 0, 0, false},
		{"default with failures", false, 2, 0, true},
		{"default with skips", false, 0, 1, true},
		{"default failures and skips", false, 1, 1, true},
		{"no-err clean run", true, 0, 0, false},
		{"no-err with failures", true, 3, 0, false},
		{"no-err with skips", true, 0, 2, false},
		{"no-err failures and skips", true, 2, 2, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := runFailed(tt.noErr, tt.failed, tt.skipped); got != tt.want {
				t.Fatalf("runFailed(%v, %d, %d) = %v, want %v",
					tt.noErr, tt.failed, tt.skipped, got, tt.want)
			}
		})
	}
}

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
