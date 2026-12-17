package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"sigs.k8s.io/yaml"
)

// Profile is one named set of msctl settings in config.yaml.
type Profile struct {
	Name             string   `json:"name"`
	GardenKubeconfig string   `json:"gardenKubeconfig"`
	LabelSelectors   []string `json:"labelSelectors"`
	FieldSelectors   []string `json:"fieldSelectors"`
}

// Config is the parsed $HOME/.msctl/config.yaml.
type Config struct {
	DefaultProfile string    `json:"defaultProfile"`
	Profiles       []Profile `json:"profiles"`
}

// Path returns $HOME/.msctl/config.yaml without creating it.
func Path() (string, error) {
	root, err := rootDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "config.yaml"), nil
}

// Load reads and parses $HOME/.msctl/config.yaml. A missing file yields an
// empty config and no error. A malformed file yields an error naming the path.
func Load() (*Config, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}
	return LoadFrom(path)
}

// LoadFrom reads and parses the config file at path. A missing file yields an
// empty config and no error. A malformed or invalid file yields an error
// naming the path.
func LoadFrom(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Config{}, nil
		}
		return nil, fmt.Errorf("reading config %q: %w", path, err)
	}
	var cfg Config
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config %q: %w", path, err)
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid config %q: %w", path, err)
	}
	return &cfg, nil
}

func (c *Config) validate() error {
	seen := make(map[string]bool, len(c.Profiles))
	for i, p := range c.Profiles {
		if p.Name == "" {
			return fmt.Errorf("profile at index %d has an empty name", i)
		}
		if seen[p.Name] {
			return fmt.Errorf("duplicate profile name %q", p.Name)
		}
		seen[p.Name] = true
	}
	if c.DefaultProfile != "" && !seen[c.DefaultProfile] {
		return fmt.Errorf("defaultProfile %q names no profile", c.DefaultProfile)
	}
	return nil
}

// Profile returns the profile with the given name, or an error listing the
// available names when it is not found.
func (c *Config) Profile(name string) (*Profile, error) {
	var names []string
	for i := range c.Profiles {
		if c.Profiles[i].Name == name {
			return &c.Profiles[i], nil
		}
		names = append(names, c.Profiles[i].Name)
	}
	return nil, fmt.Errorf("profile %q not found; available: %s", name, strings.Join(names, ", "))
}

// Resolve selects the active profile: flagProfile if non-empty, else the
// defaultProfile if set, else nil. A named profile that does not exist is an
// error.
func (c *Config) Resolve(flagProfile string) (*Profile, error) {
	if flagProfile != "" {
		return c.Profile(flagProfile)
	}
	if c.DefaultProfile != "" {
		return c.Profile(c.DefaultProfile)
	}
	return nil, nil
}
