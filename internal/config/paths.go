package config

import (
	"os"
	"path/filepath"
	"strings"
)

const rootDirName = ".msctl"

// ProjectNameFromNamespace derives the on-disk project name from a garden
// project namespace. Gardener project namespaces are "garden-<project>"; the
// "garden-" prefix is stripped. A bare "garden" namespace is returned as-is.
func ProjectNameFromNamespace(namespace string) string {
	const prefix = "garden-"
	if strings.HasPrefix(namespace, prefix) && len(namespace) > len(prefix) {
		return namespace[len(prefix):]
	}
	return namespace
}

func rootDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, rootDirName), nil
}

// ProjectDir returns $HOME/.msctl/<project> without creating it.
func ProjectDir(project string) (string, error) {
	root, err := rootDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, project), nil
}

// EnsureProjectDir returns $HOME/.msctl/<project>, creating it if needed.
func EnsureProjectDir(project string) (string, error) {
	dir, err := ProjectDir(project)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// ShootKubeconfigPath returns the path to a shoot's generated kubeconfig.
func ShootKubeconfigPath(project, shoot string) (string, error) {
	dir, err := ProjectDir(project)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, shoot+".kubeconfig"), nil
}
