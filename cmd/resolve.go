package cmd

import (
	"strings"

	"github.com/pPrecel/multishootctl/internal/config"
)

// resolveKubeconfig picks the garden kubeconfig: the flag value if set, else
// the env value, else the profile's gardenKubeconfig, else "".
func resolveKubeconfig(flag, env string, profile *config.Profile) string {
	if flag != "" {
		return flag
	}
	if env != "" {
		return env
	}
	if profile != nil {
		return profile.GardenKubeconfig
	}
	return ""
}

// resolveConfigPath picks the config file path: the flag value if set, else
// the env value if set, else the default $HOME/.msctl/config.yaml.
func resolveConfigPath(flag, env string) (string, error) {
	if flag != "" {
		return flag, nil
	}
	if env != "" {
		return env, nil
	}
	return config.Path()
}

// mergeSelectors comma-joins the profile's selector entries followed by the
// flag value, dropping any empty pieces. The result is a single selector
// string whose requirements the API server AND-combines.
func mergeSelectors(profileSelectors []string, flag string) string {
	var parts []string
	for _, s := range profileSelectors {
		if s != "" {
			parts = append(parts, s)
		}
	}
	if flag != "" {
		parts = append(parts, flag)
	}
	return strings.Join(parts, ",")
}
