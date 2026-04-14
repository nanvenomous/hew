package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nanvenomous/hew/internal/config"
	"github.com/nanvenomous/hew/internal/ollama"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Print the active configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfgPath, _ := config.ConfigFilePath()

		token := ollamaToken
		if token != "" {
			token = strings.Repeat("*", len(token)-4) + token[len(token)-4:]
		}

		fmt.Printf("config file:   %s\n", cfgPath)
		fmt.Printf("temporal:      %s\n", temporalAddr)
		fmt.Printf("ollama:        %s\n", ollamaAddr)
		fmt.Printf("model:         %s\n", ollamaModel)
		fmt.Printf("ollama token:  %s\n", maskOrNone(token))
		fmt.Printf("db:            %s\n", dbURL)
		fmt.Printf("max tokens:    %d\n", ollama.DefaultMaxTokens)
		return nil
	},
}

func maskOrNone(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}

func init() {
	rootCmd.AddCommand(configCmd)
}
