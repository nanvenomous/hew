package cmd

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"go.temporal.io/sdk/client"

	"github.com/nanvenomous/hew/internal/config"
	"github.com/nanvenomous/hew/internal/db"
	wf "github.com/nanvenomous/hew/internal/workflow"
	"github.com/nanvenomous/hew/internal/workspace"
)

var nonAlphanumRe = regexp.MustCompile(`[^a-z0-9]+`)

func workflowID(planName, workDir string) string {
	slug := func(s string) string {
		s = strings.ToLower(s)
		s = nonAlphanumRe.ReplaceAllString(s, "-")
		return strings.Trim(s, "-")
	}
	ts := time.Now().Format("20060102-150405")
	return fmt.Sprintf("hew-%s-%s-%s", slug(planName), slug(filepath.Base(workDir)), ts)
}

var buildCmd = &cobra.Command{
	Use:   "build [plan-id]",
	Short: "Start a build workflow from a plan",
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
		plan, err := q.GetPlan(context.Background(), int32(planID))
		if err != nil {
			return fmt.Errorf("get plan #%d: %w", planID, err)
		}

		// Use the plan's workspace as the working directory.
		workDir := plan.Workspace

		// Load workspace config for validation command.
		wsCfg, err := workspace.LoadConfig(workDir)
		if err != nil {
			return fmt.Errorf("load workspace config: %w", err)
		}
		if wsCfg.Validate != "" {
			fmt.Printf("validate command: %s\n", wsCfg.Validate)
		}

		c, err := client.Dial(client.Options{HostPort: temporalAddr})
		if err != nil {
			return err
		}
		defer c.Close()

		wfPlan := wf.Plan{
			PlanContent:     plan.Content,
			WorkDir:         workDir,
			Model:           ollamaModel,
			Provider:        provider,
			OllamaURL:       ollamaAddr,
			OllamaToken:     ollamaToken,
			ValidateCommand: wsCfg.Validate,
			MaxTokens:       maxTokens,
		}

		run, err := c.ExecuteWorkflow(
			context.Background(),
			client.StartWorkflowOptions{
				ID:        workflowID(plan.Name, workDir),
				TaskQueue: wf.TaskQueue,
			},
			wf.BuildWorkflow,
			wfPlan,
		)
		if err != nil {
			return err
		}

		build, err := q.CreateBuild(context.Background(), db.CreateBuildParams{
			PlanID:     int32(planID),
			WorkflowID: run.GetID(),
			RunID:      run.GetRunID(),
			Status:     "started",
		})
		if err != nil {
			return fmt.Errorf("record build: %w", err)
		}

		fmt.Printf("started build #%d for plan #%d: %s\n", build.ID, planID, plan.Name)
		fmt.Printf("workspace: %s\n", workDir)
		fmt.Printf("workflow: %s (run: %s)\n", run.GetID(), run.GetRunID())
		fmt.Printf("view in Temporal UI: %s\n", config.WorkflowURL(run.GetID(), run.GetRunID()))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(buildCmd)
}
