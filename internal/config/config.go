package config

import (
	"fmt"
	"os"
	"path/filepath"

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

// ConfigPath returns $HOME/.msctl/config.yaml without creating it.
func ConfigPath() (string, error) {
	root, err := rootDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "config.yaml"), nil
}

// Load reads and parses $HOME/.msctl/config.yaml. A missing file yields an
// empty config and no error. A malformed file yields an error naming the path.
func Load() (*Config, error) {
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}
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
	return &cfg, nil
}
