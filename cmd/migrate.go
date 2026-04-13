package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var migrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Run database migrations",
	RunE: func(cmd *cobra.Command, args []string) error {
		schema, err := os.ReadFile("db/schema.sql")
		if err != nil {
			return fmt.Errorf("read schema: %w", err)
		}

		conn, err := openDB()
		if err != nil {
			return fmt.Errorf("connect to db: %w", err)
		}
		defer conn.Close()

		if _, err := conn.Exec(string(schema)); err != nil {
			return fmt.Errorf("apply schema: %w", err)
		}

		fmt.Println("migrations applied")
		return nil
	},
}

func init() {
	rootCmd.AddCommand(migrateCmd)
}
