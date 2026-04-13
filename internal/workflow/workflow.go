package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/nanvenomous/hew/internal/agent"
	"github.com/nanvenomous/hew/internal/ollama"
)

const TaskQueue = "hew-agents"

// Plan is the top-level input to a build workflow.
type Plan struct {
	PlanFile string `json:"plan_file"`
	WorkDir  string `json:"work_dir"`
	Model    string `json:"model"`
	OllamaURL string `json:"ollama_url"`
}

// PlanFile is the JSON structure of a plan file on disk.
type PlanFile struct {
	Tasks []PlanTask `json:"tasks"`
}

type PlanTask struct {
	ID          string `json:"id"`
	Description string `json:"description"`
}

// BuildWorkflow reads a plan and fans out agent tasks with bounded concurrency.
func BuildWorkflow(ctx workflow.Context, plan Plan) ([]agent.Result, error) {
	// Read the plan file in an activity so it's recorded in history.
	var planData PlanFile
	actCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			MaximumAttempts: 3,
		},
	})
	if err := workflow.ExecuteActivity(actCtx, ReadPlanActivity, plan.PlanFile).Get(ctx, &planData); err != nil {
		return nil, fmt.Errorf("read plan: %w", err)
	}

	// Fan out agent tasks. Use a semaphore to bound concurrency.
	maxConcurrent := 2
	sem := workflow.NewSemaphore(ctx, int64(maxConcurrent))
	var futures []workflow.Future

	agentOpts := workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute,
		HeartbeatTimeout:    30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			MaximumAttempts: 2,
		},
	}

	for _, pt := range planData.Tasks {
		if err := sem.Acquire(ctx, 1); err != nil {
			return nil, fmt.Errorf("acquire semaphore: %w", err)
		}

		task := agent.Task{
			ID:          pt.ID,
			Description: pt.Description,
			WorkDir:     plan.WorkDir,
		}

		agentCtx := workflow.WithActivityOptions(ctx, agentOpts)
		future := workflow.ExecuteActivity(agentCtx, RunAgentActivity, task, plan.OllamaURL, plan.Model)

		// Release semaphore when done.
		workflow.Go(ctx, func(gCtx workflow.Context) {
			_ = future.Get(gCtx, nil)
			sem.Release(1)
		})

		futures = append(futures, future)
	}

	// Collect results.
	var results []agent.Result
	for _, f := range futures {
		var r agent.Result
		if err := f.Get(ctx, &r); err != nil {
			results = append(results, agent.Result{Error: err.Error()})
		} else {
			results = append(results, r)
		}
	}

	return results, nil
}

// ReadPlanActivity reads and parses a plan file from disk.
func ReadPlanActivity(ctx context.Context, path string) (PlanFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return PlanFile{}, fmt.Errorf("read %s: %w", path, err)
	}
	var pf PlanFile
	if err := json.Unmarshal(data, &pf); err != nil {
		return PlanFile{}, fmt.Errorf("parse plan: %w", err)
	}
	return pf, nil
}

// RunAgentActivity runs a single agent to completion.
func RunAgentActivity(ctx context.Context, task agent.Task, ollamaURL, model string) (agent.Result, error) {
	client := ollama.NewClient(ollamaURL, model)
	return agent.Run(ctx, client, task), nil
}
