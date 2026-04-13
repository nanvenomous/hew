package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nanvenomous/hew/internal/db"
)

var plansCmd = &cobra.Command{
	Use:   "plans",
	Short: "List plans for the current directory",
	RunE: func(cmd *cobra.Command, args []string) error {
		all, _ := cmd.Flags().GetBool("all")

		conn, err := openDB()
		if err != nil {
			return fmt.Errorf("connect to db: %w", err)
		}
		defer conn.Close()

		q := db.New(conn)
		workspace := getWorkspace()

		if all {
			// For --all we'd need a ListPlans query; for now just show current workspace.
			fmt.Println("(--all not yet implemented, showing current workspace)")
		}

		plans, err := q.ListPlansByWorkspace(context.Background(), workspace)
		if err != nil {
			return fmt.Errorf("list plans: %w", err)
		}

		if len(plans) == 0 {
			fmt.Printf("no plans for %s\n", workspace)
			fmt.Println("create one with: hew plan \"description\"")
			return nil
		}

		fmt.Printf("plans for %s\n\n", workspace)
		fmt.Printf("%-4s  %-40s  %s\n", "ID", "NAME", "CREATED")
		for _, p := range plans {
			name := p.Name
			if len(name) > 40 {
				name = name[:37] + "..."
			}
			fmt.Printf("%-4d  %-40s  %s\n", p.ID, name, p.CreatedAt.Local().Format("2006-01-02 15:04"))
		}

		return nil
	},
}

func init() {
	plansCmd.Flags().BoolP("all", "a", false, "Show plans for all workspaces")
	rootCmd.AddCommand(plansCmd)
}
