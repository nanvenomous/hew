package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"go.temporal.io/sdk/client"

	wf "github.com/nanvenomous/hew/internal/workflow"
)

var buildCmd = &cobra.Command{
	Use:   "build [plan.json]",
	Short: "Start a build workflow from a plan file",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		planFile, err := filepath.Abs(args[0])
		if err != nil {
			return err
		}

		workDir, _ := cmd.Flags().GetString("workdir")
		if workDir == "" {
			workDir, _ = os.Getwd()
		}

		c, err := client.Dial(client.Options{HostPort: temporalAddr})
		if err != nil {
			return err
		}
		defer c.Close()

		plan := wf.Plan{
			PlanFile:  planFile,
			WorkDir:   workDir,
			Model:     ollamaModel,
			OllamaURL: ollamaAddr,
		}

		run, err := c.ExecuteWorkflow(
			context.Background(),
			client.StartWorkflowOptions{TaskQueue: wf.TaskQueue},
			wf.BuildWorkflow,
			plan,
		)
		if err != nil {
			return err
		}

		fmt.Printf("started build workflow: %s (run: %s)\n", run.GetID(), run.GetRunID())
		fmt.Printf("view in Temporal UI: http://localhost:8080/namespaces/default/workflows/%s/%s\n", run.GetID(), run.GetRunID())
		return nil
	},
}

func init() {
	buildCmd.Flags().String("workdir", "", "Working directory for agents (default: cwd)")
	rootCmd.AddCommand(buildCmd)
}
