package cmd

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/lib/pq"
	"github.com/spf13/cobra"

	"github.com/nanvenomous/hew/internal/config"
)

var (
	temporalAddr string
	provider     string
	ollamaAddr   string
	ollamaModel  string
	ollamaToken  string
	dbURL        string
	maxTokens    int
)

var rootCmd = &cobra.Command{
	Use:   "hew",
	Short: "Local agentic coding orchestrator",
	Long:  "hew orchestrates local AI coding agents using Temporal and a local LLM backend.",
	Run:   func(cmd *cobra.Command, args []string) { cmd.Help() },
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.LoadUserConfig()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		flags := cmd.Flags()
		if !flags.Changed("temporal") && cfg.TemporalAddr != "" {
			temporalAddr = cfg.TemporalAddr
		}
		if !flags.Changed("provider") && cfg.Provider != "" {
			provider = cfg.Provider
		}
		if !flags.Changed("ollama") && cfg.OllamaURL != "" {
			ollamaAddr = cfg.OllamaURL
		}
		if !flags.Changed("model") && cfg.OllamaModel != "" {
			ollamaModel = cfg.OllamaModel
		}
		if !flags.Changed("db") && cfg.PostgresURL != "" {
			dbURL = cfg.PostgresURL
		}
		if !flags.Changed("ollama-token") && cfg.OllamaToken != "" {
			ollamaToken = cfg.OllamaToken
		}
		if !flags.Changed("max-tokens") && cfg.MaxTokens > 0 {
			maxTokens = cfg.MaxTokens
		}
		provider, err = config.NormalizeProvider(provider)
		if err != nil {
			return err
		}
		return nil
	},
}

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func openDB() (*sql.DB, error) {
	return sql.Open("postgres", dbURL)
}

func getWorkspace() string {
	wd, _ := os.Getwd()
	return wd
}

// fileTree walks the workspace and returns a compact listing of files,
// skipping common noise directories. Used as LLM context during planning.
func fileTree(root string, maxFiles int) string {
	skip := map[string]bool{
		".git": true, "node_modules": true, "vendor": true,
		"__pycache__": true, ".next": true, "dist": true,
		"build": true, ".terraform": true, ".venv": true,
	}

	var lines []string
	count := 0
	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if count >= maxFiles {
			return filepath.SkipAll
		}

		rel, _ := filepath.Rel(root, path)
		if rel == "." {
			return nil
		}

		// Skip noisy directories.
		name := info.Name()
		if info.IsDir() && skip[name] {
			return filepath.SkipDir
		}

		lines = append(lines, rel)
		count++
		return nil
	})

	if count >= maxFiles {
		lines = append(lines, "... (truncated)")
	}

	return strings.Join(lines, "\n")
}

func init() {
	rootCmd.PersistentFlags().StringVar(&temporalAddr, "temporal", config.DefaultTemporalAddr, "Temporal server address")
	rootCmd.PersistentFlags().StringVar(&provider, "provider", config.DefaultProvider, "LLM provider to use: ollama or openai")
	rootCmd.PersistentFlags().StringVar(&ollamaAddr, "ollama", config.DefaultOllamaURL, "LLM API base URL")
	rootCmd.PersistentFlags().StringVar(&ollamaModel, "model", config.DefaultOllamaModel, "Model to use with the selected provider")
	rootCmd.PersistentFlags().StringVar(&ollamaToken, "ollama-token", "", "Bearer token for the LLM Authorization header")
	rootCmd.PersistentFlags().StringVar(&dbURL, "db", config.DefaultPostgresURL, "PostgreSQL connection string")
	rootCmd.PersistentFlags().IntVar(&maxTokens, "max-tokens", config.DefaultMaxTokens, "max tokens per LLM response before retry with no limit")
}
