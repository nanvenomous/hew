package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

var (
	temporalAddr string
	ollamaAddr   string
	ollamaModel  string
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

func init() {
	rootCmd.PersistentFlags().StringVar(&temporalAddr, "temporal", "localhost:7233", "Temporal server address")
	rootCmd.PersistentFlags().StringVar(&ollamaAddr, "ollama", "http://localhost:11434", "Ollama API address")
	rootCmd.PersistentFlags().StringVar(&ollamaModel, "model", "qwen2.5-coder:7b", "Ollama model to use")
}
