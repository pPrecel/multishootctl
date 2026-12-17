package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPath_UnderHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	got, err := Path()
	if err != nil {
		t.Fatalf("Path returned error: %v", err)
	}
	want := filepath.Join(home, ".msctl", "config.yaml")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func writeConfig(t *testing.T, home, body string) {
	t.Helper()
	dir := filepath.Join(home, ".msctl")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(body), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestLoad_MissingFileReturnsEmpty(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg == nil {
		t.Fatal("Load returned nil config")
	}
	if len(cfg.Profiles) != 0 || cfg.DefaultProfile != "" {
		t.Fatalf("expected empty config, got %+v", cfg)
	}
}

func TestLoad_ValidFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeConfig(t, home, `
defaultProfile: dev
profiles:
  - name: dev
    gardenKubeconfig: /tmp/dev.kubeconfig
    labelSelectors:
      - env=dev
      - region in (eu,us)
    fieldSelectors:
      - metadata.name!=broken
`)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.DefaultProfile != "dev" {
		t.Fatalf("DefaultProfile = %q", cfg.DefaultProfile)
	}
	if len(cfg.Profiles) != 1 {
		t.Fatalf("got %d profiles", len(cfg.Profiles))
	}
	p := cfg.Profiles[0]
	if p.Name != "dev" || p.GardenKubeconfig != "/tmp/dev.kubeconfig" {
		t.Fatalf("profile = %+v", p)
	}
	if len(p.LabelSelectors) != 2 || p.LabelSelectors[1] != "region in (eu,us)" {
		t.Fatalf("labelSelectors = %v", p.LabelSelectors)
	}
	if len(p.FieldSelectors) != 1 || p.FieldSelectors[0] != "metadata.name!=broken" {
		t.Fatalf("fieldSelectors = %v", p.FieldSelectors)
	}
}

func TestLoad_MalformedYAMLErrors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeConfig(t, home, "profiles: [this is not: valid: yaml")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for malformed YAML, got nil")
	}
}

func TestLoad_DuplicateProfileNamesError(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeConfig(t, home, `
profiles:
  - name: dev
  - name: dev
`)

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for duplicate profile names, got nil")
	}
}

func TestLoad_DefaultProfileMustExist(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeConfig(t, home, `
defaultProfile: nope
profiles:
  - name: dev
`)

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for unknown defaultProfile, got nil")
	}
}

func TestLoad_EmptyProfileNameError(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeConfig(t, home, `
profiles:
  - name: ""
`)

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for empty profile name, got nil")
	}
}

func TestProfile_HitAndMiss(t *testing.T) {
	cfg := &Config{Profiles: []Profile{{Name: "dev"}, {Name: "prod"}}}

	p, err := cfg.Profile("prod")
	if err != nil {
		t.Fatalf("Profile(prod) error: %v", err)
	}
	if p.Name != "prod" {
		t.Fatalf("got %q", p.Name)
	}

	_, err = cfg.Profile("missing")
	if err == nil {
		t.Fatal("expected error for missing profile")
	}
}

func TestResolve_Precedence(t *testing.T) {
	cfg := &Config{
		DefaultProfile: "dev",
		Profiles:       []Profile{{Name: "dev"}, {Name: "prod"}},
	}

	p, err := cfg.Resolve("prod")
	if err != nil || p == nil || p.Name != "prod" {
		t.Fatalf("flag: p=%v err=%v", p, err)
	}

	p, err = cfg.Resolve("")
	if err != nil || p == nil || p.Name != "dev" {
		t.Fatalf("default: p=%v err=%v", p, err)
	}

	empty := &Config{Profiles: []Profile{{Name: "dev"}}}
	p, err = empty.Resolve("")
	if err != nil || p != nil {
		t.Fatalf("none: p=%v err=%v", p, err)
	}

	if _, err := cfg.Resolve("ghost"); err == nil {
		t.Fatal("expected error for missing flag profile")
	}
}

func TestLoadFrom_MissingFileReturnsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nope.yaml")

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom returned error: %v", err)
	}
	if cfg == nil {
		t.Fatal("LoadFrom returned nil config")
	}
	if len(cfg.Profiles) != 0 || cfg.DefaultProfile != "" {
		t.Fatalf("expected empty config, got %+v", cfg)
	}
}

func TestLoadFrom_ValidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := `
defaultProfile: dev
profiles:
  - name: dev
    gardenKubeconfig: /tmp/dev.kubeconfig
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom returned error: %v", err)
	}
	if cfg.DefaultProfile != "dev" || len(cfg.Profiles) != 1 {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestLoadFrom_MalformedNamesPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("profiles: [this is not: valid: yaml"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	_, err := LoadFrom(path)
	if err == nil {
		t.Fatal("expected error for malformed YAML, got nil")
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("error %q does not name path %q", err, path)
	}
}
