package cmd

import (
	"testing"

	"github.com/pPrecel/multishootctl/internal/config"
)

func TestResolveKubeconfig_Precedence(t *testing.T) {
	prof := &config.Profile{GardenKubeconfig: "/profile.kc"}

	// Flag wins over env and profile.
	if got := resolveKubeconfig("/flag.kc", "/env.kc", prof); got != "/flag.kc" {
		t.Fatalf("flag: got %q", got)
	}
	// Env wins over profile when no flag.
	if got := resolveKubeconfig("", "/env.kc", prof); got != "/env.kc" {
		t.Fatalf("env: got %q", got)
	}
	// Profile used when no flag or env.
	if got := resolveKubeconfig("", "", prof); got != "/profile.kc" {
		t.Fatalf("profile: got %q", got)
	}
	// Nothing set -> empty.
	if got := resolveKubeconfig("", "", nil); got != "" {
		t.Fatalf("none: got %q", got)
	}
}

func TestMergeSelectors_ProfileAndFlag(t *testing.T) {
	prof := &config.Profile{
		LabelSelectors: []string{"env=dev", "region in (eu,us)"},
	}

	// Profile entries then flag, comma-joined.
	if got := mergeSelectors(prof.LabelSelectors, "tier=api"); got != "env=dev,region in (eu,us),tier=api" {
		t.Fatalf("merge: got %q", got)
	}
	// Empty flag dropped.
	if got := mergeSelectors(prof.LabelSelectors, ""); got != "env=dev,region in (eu,us)" {
		t.Fatalf("empty flag: got %q", got)
	}
	// Nil profile slice, only flag.
	if got := mergeSelectors(nil, "tier=api"); got != "tier=api" {
		t.Fatalf("only flag: got %q", got)
	}
	// Both empty -> empty.
	if got := mergeSelectors(nil, ""); got != "" {
		t.Fatalf("both empty: got %q", got)
	}
}

func TestResolveConfigPath_Precedence(t *testing.T) {
	// Flag wins over env.
	if got, err := resolveConfigPath("/flag.yaml", "/env.yaml"); err != nil || got != "/flag.yaml" {
		t.Fatalf("flag: got %q err %v", got, err)
	}
	// Env wins when no flag.
	if got, err := resolveConfigPath("", "/env.yaml"); err != nil || got != "/env.yaml" {
		t.Fatalf("env: got %q err %v", got, err)
	}
	// Default (from config.Path) when neither set.
	want, err := config.Path()
	if err != nil {
		t.Fatalf("config.Path: %v", err)
	}
	if got, err := resolveConfigPath("", ""); err != nil || got != want {
		t.Fatalf("default: got %q want %q err %v", got, want, err)
	}
}
