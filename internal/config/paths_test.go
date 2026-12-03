package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectDir_BuildsUnderHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	dir, err := ProjectDir("ch-dev")
	if err != nil {
		t.Fatalf("ProjectDir returned error: %v", err)
	}
	want := filepath.Join(home, ".msctl", "ch-dev")
	if dir != want {
		t.Fatalf("got %q, want %q", dir, want)
	}
}

func TestEnsureProjectDir_CreatesDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	dir, err := EnsureProjectDir("ch-dev")
	if err != nil {
		t.Fatalf("EnsureProjectDir returned error: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat %q: %v", dir, err)
	}
	if !info.IsDir() {
		t.Fatalf("%q is not a directory", dir)
	}
}

func TestShootKubeconfigPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	got, err := ShootKubeconfigPath("ch-dev", "dev-tower")
	if err != nil {
		t.Fatalf("ShootKubeconfigPath returned error: %v", err)
	}
	want := filepath.Join(home, ".msctl", "ch-dev", "dev-tower.kubeconfig")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestProjectNameFromNamespace_StripsGardenPrefix(t *testing.T) {
	if got := ProjectNameFromNamespace("garden-ch-dev"); got != "ch-dev" {
		t.Fatalf("got %q, want %q", got, "ch-dev")
	}
	if got := ProjectNameFromNamespace("garden"); got != "garden" {
		t.Fatalf("got %q, want %q", got, "garden")
	}
}
