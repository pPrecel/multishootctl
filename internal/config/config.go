package config

import (
	"path/filepath"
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
