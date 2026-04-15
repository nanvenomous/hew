package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const (
	DefaultTemporalAddr   = "localhost:7233"
	DefaultOllamaURL      = "http://localhost:11434"
	DefaultOllamaModel    = "gemma4:26b"
	DefaultPostgresURL    = "postgres://hew:hew@localhost:5432/hew?sslmode=disable"
	DefaultMaxTokens      = 4096
	DockerHostGatewayName = "host.docker.internal"
	TemporalUIPort        = "8233"
	TemporalUIBase        = "http://localhost:" + TemporalUIPort
)

// UserConfig holds user-level settings persisted to ~/.config/hew/config.yaml.
// Any field left empty means "use the flag default".
type UserConfig struct {
	TemporalAddr string `yaml:"temporal,omitempty"`
	OllamaURL    string `yaml:"ollama,omitempty"`
	OllamaModel  string `yaml:"model,omitempty"`
	PostgresURL  string `yaml:"db,omitempty"`
	OllamaToken  string `yaml:"ollama_token,omitempty"`
	MaxTokens    int    `yaml:"max_tokens,omitempty"`
}

func ConfigFilePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "hew", "config.yaml"), nil
}

func defaultUserConfig() *UserConfig {
	return &UserConfig{
		TemporalAddr: DefaultTemporalAddr,
		OllamaURL:    DefaultOllamaURL,
		OllamaModel:  DefaultOllamaModel,
		PostgresURL:  DefaultPostgresURL,
	}
}

func LoadUserConfig() (*UserConfig, error) {
	path, err := ConfigFilePath()
	if err != nil {
		return defaultUserConfig(), nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		cfg := defaultUserConfig()
		if err := SaveUserConfig(cfg); err != nil {
			return cfg, fmt.Errorf("write default config: %w", err)
		}
		return cfg, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg UserConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func SaveUserConfig(cfg *UserConfig) error {
	path, err := ConfigFilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func WorkflowURL(workflowID, runID string) string {
	return TemporalUIBase + "/namespaces/default/workflows/" + workflowID + "/" + runID
}
