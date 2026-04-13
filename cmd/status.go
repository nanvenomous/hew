package cmd

import (
	"context"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
	"go.temporal.io/sdk/client"

	"github.com/nanvenomous/hew/internal/agent"
	"github.com/nanvenomous/hew/internal/db"
)

var statusCmd = &cobra.Command{
	Use:   "status [plan-id]",
	Short: "Check the status of the latest build for a plan",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		planID, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("plan-id must be a number: %w", err)
		}

		conn, err := openDB()
		if err != nil {
			return fmt.Errorf("connect to db: %w", err)
		}
		defer conn.Close()

		q := db.New(conn)
		build, err := q.GetBuildByPlanID(context.Background(), int32(planID))
		if err != nil {
			return fmt.Errorf("no build found for plan #%d: %w", planID, err)
		}

		c, err := client.Dial(client.Options{HostPort: temporalAddr})
		if err != nil {
			return err
		}
		defer c.Close()

		desc, err := c.DescribeWorkflowExecution(context.Background(), build.WorkflowID, "")
		if err != nil {
			return err
		}

		info := desc.WorkflowExecutionInfo
		fmt.Printf("Plan:     #%d\n", planID)
		fmt.Printf("Build:    #%d\n", build.ID)
		fmt.Printf("Workflow: %s\n", info.Execution.WorkflowId)
		fmt.Printf("Run ID:   %s\n", info.Execution.RunId)
		fmt.Printf("Status:   %s\n", info.Status.String())

		if info.Status.String() == "Completed" {
			run := c.GetWorkflow(context.Background(), build.WorkflowID, "")
			var results []agent.Result
			if err := run.Get(context.Background(), &results); err == nil {
				fmt.Println("\nResults:")
				for _, r := range results {
					fmt.Printf("  [%s] %s\n", r.TaskID, r.Summary)
					if r.Error != "" {
						fmt.Printf("    ERROR: %s\n", r.Error)
					}
				}
			}
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(statusCmd)
}
