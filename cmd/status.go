package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"go.temporal.io/sdk/client"

	"github.com/nanvenomous/hew/internal/agent"
)

var statusCmd = &cobra.Command{
	Use:   "status [workflow-id]",
	Short: "Check the status of a build workflow",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		workflowID := args[0]

		c, err := client.Dial(client.Options{HostPort: temporalAddr})
		if err != nil {
			return err
		}
		defer c.Close()

		desc, err := c.DescribeWorkflowExecution(context.Background(), workflowID, "")
		if err != nil {
			return err
		}

		info := desc.WorkflowExecutionInfo
		fmt.Printf("Workflow: %s\n", info.Execution.WorkflowId)
		fmt.Printf("Run ID:   %s\n", info.Execution.RunId)
		fmt.Printf("Status:   %s\n", info.Status.String())

		// If completed, try to get results.
		if info.Status.String() == "Completed" {
			run := c.GetWorkflow(context.Background(), workflowID, "")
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
