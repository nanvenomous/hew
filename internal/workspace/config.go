package workspace

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const ConfigFile = ".hew.yaml"

// Config represents per-workspace configuration loaded from .hew.yaml.
type Config struct {
	Validate string `yaml:"validate"`
}

// LoadConfig reads .hew.yaml from the given directory.
// Returns an empty Config (not an error) if the file doesn't exist.
func LoadConfig(dir string) (Config, error) {
	path := filepath.Join(dir, ConfigFile)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, nil
		}
		return Config{}, err
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
