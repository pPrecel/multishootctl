package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersionCommand_PrintsBuildInfo(t *testing.T) {
	origV, origC, origD := Version, Commit, Date
	t.Cleanup(func() { Version, Commit, Date = origV, origC, origD })

	Version, Commit, Date = "v1.2.3", "abc1234", "2026-12-03"

	cmd := newVersionCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("version command returned error: %v", err)
	}

	got := out.String()
	for _, want := range []string{"v1.2.3", "abc1234", "2026-12-03"} {
		if !strings.Contains(got, want) {
			t.Fatalf("version output %q missing %q", got, want)
		}
	}
}

func TestVersionDefaults(t *testing.T) {
	if Version != "dev" {
		t.Fatalf("default Version = %q, want \"dev\"", Version)
	}
}
