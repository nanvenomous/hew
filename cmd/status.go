package cmd

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"go.temporal.io/sdk/client"

	"github.com/nanvenomous/hew/internal/agent"
	"github.com/nanvenomous/hew/internal/db"
)

var statusVerbose bool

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
				fmt.Println("\nTasks:")
				for _, r := range results {
					printTaskResult(r, statusVerbose)
				}
			}
		}

		return nil
	},
}

func printTaskResult(r agent.Result, verbose bool) {
	status := "ok"
	if r.Error != "" {
		status = "FAIL"
	} else if !r.Validated {
		status = "warn"
	}

	summary := strings.TrimSpace(r.Summary)
	if summary == "" {
		summary = "(no output)"
	}

	if verbose {
		fmt.Printf("  [%s] %s\n%s\n\n", r.TaskID, status, indent(summary, "    "))
	} else {
		fmt.Printf("  [%s] %-4s  %s\n", r.TaskID, status, firstLine(summary))
	}

	if r.Error != "" {
		fmt.Printf("         error: %s\n", firstLine(r.Error))
	}
}

// firstLine returns the first non-empty line of s, truncated to 100 chars.
func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			if len(line) > 100 {
				return line[:97] + "..."
			}
			return line
		}
	}
	return s
}

func indent(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = prefix + l
	}
	return strings.Join(lines, "\n")
}

func init() {
	statusCmd.Flags().BoolVarP(&statusVerbose, "verbose", "v", false, "show full agent summaries")
	rootCmd.AddCommand(statusCmd)
}
