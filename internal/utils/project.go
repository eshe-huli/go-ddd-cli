package utils

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const ConfigFile = ".ddd.json"

// ProjectConfig holds the project configuration
type ProjectConfig struct {
	ProjectName string   `json:"projectName"`
	ModulePath  string   `json:"modulePath"`
	Modules     []string `json:"modules"`
}

// FindProjectRoot walks up directories to find .ddd.json
func FindProjectRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, ConfigFile)); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("not in a DDD project (no %s found)", ConfigFile)
		}
		dir = parent
	}
}

// LoadConfig loads the project configuration
func LoadConfig() (*ProjectConfig, string, error) {
	root, err := FindProjectRoot()
	if err != nil {
		return nil, "", err
	}

	data, err := os.ReadFile(filepath.Join(root, ConfigFile))
	if err != nil {
		return nil, "", err
	}

	var cfg ProjectConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, "", err
	}

	return &cfg, root, nil
}

// SaveConfig saves the project configuration
func SaveConfig(root string, cfg *ProjectConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, ConfigFile), data, 0644)
}
