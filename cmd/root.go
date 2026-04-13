package cmd

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/lib/pq"
	"github.com/spf13/cobra"

	"github.com/nanvenomous/hew/internal/config"
)

var (
	temporalAddr string
	ollamaAddr   string
	ollamaModel  string
	dbURL        string
)

var rootCmd = &cobra.Command{
	Use:   "hew",
	Short: "Local agentic coding orchestrator",
	Long:  "hew orchestrates local AI coding agents using Ollama and Temporal.",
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
	rootCmd.PersistentFlags().StringVar(&ollamaAddr, "ollama", config.DefaultOllamaURL, "Ollama API address")
	rootCmd.PersistentFlags().StringVar(&ollamaModel, "model", config.DefaultOllamaModel, "Ollama model to use")
	rootCmd.PersistentFlags().StringVar(&dbURL, "db", config.DefaultPostgresURL, "PostgreSQL connection string")
}
