package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	wf "github.com/nanvenomous/hew/internal/workflow"
)

var planCmd = &cobra.Command{
	Use:   "plan",
	Short: "Create a plan file from task descriptions",
	Long:  "Create a JSON plan file. Pass task descriptions as arguments.",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		outPath, _ := cmd.Flags().GetString("out")

		var tasks []wf.PlanTask
		for i, desc := range args {
			tasks = append(tasks, wf.PlanTask{
				ID:          fmt.Sprintf("task-%d", i+1),
				Description: desc,
			})
		}

		plan := wf.PlanFile{Tasks: tasks}
		data, err := json.MarshalIndent(plan, "", "  ")
		if err != nil {
			return err
		}

		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(outPath, data, 0o644); err != nil {
			return err
		}

		fmt.Printf("wrote plan with %d tasks to %s\n", len(tasks), outPath)
		return nil
	},
}

func init() {
	planCmd.Flags().StringP("out", "o", "plan.json", "Output path for the plan file")
	rootCmd.AddCommand(planCmd)
}
