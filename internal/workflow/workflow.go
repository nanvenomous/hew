package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/nanvenomous/hew/internal/agent"
	"github.com/nanvenomous/hew/internal/ollama"
)

const TaskQueue = "hew-agents"

// Plan is the top-level input to a build workflow.
type Plan struct {
	PlanContent     string `json:"plan_content"`
	WorkDir         string `json:"work_dir"`
	Model           string `json:"model"`
	Provider        string `json:"provider,omitempty"`
	OllamaURL       string `json:"ollama_url"`
	OllamaToken     string `json:"ollama_token,omitempty"`
	ValidateCommand string `json:"validate_command,omitempty"`
	MaxTokens       int    `json:"max_tokens,omitempty"`
}

// DecomposedTask is a single task extracted from a freeform plan by the LLM.
type DecomposedTask struct {
	ID          string `json:"id"`
	Description string `json:"description"`
}

// BuildWorkflow decomposes a markdown plan into tasks and fans out agents.
func BuildWorkflow(ctx workflow.Context, plan Plan) ([]agent.Result, error) {
	// Decompose the plan into discrete tasks using the LLM.
	decomposeOpts := workflow.ActivityOptions{
		StartToCloseTimeout: 2 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 3},
	}
	var tasks []DecomposedTask
	decomposeCtx := workflow.WithActivityOptions(ctx, decomposeOpts)
	if err := workflow.ExecuteActivity(decomposeCtx, DecomposePlanActivity, plan.PlanContent, plan.OllamaURL, plan.Model, plan.OllamaToken, plan.MaxTokens, plan.Provider).Get(ctx, &tasks); err != nil {
		return nil, fmt.Errorf("decompose plan: %w", err)
	}

	// Fan out agent tasks with bounded concurrency.
	maxConcurrent := 2
	sem := workflow.NewSemaphore(ctx, int64(maxConcurrent))
	var futures []workflow.Future

	agentOpts := workflow.ActivityOptions{
		StartToCloseTimeout: 60 * time.Minute,
		HeartbeatTimeout:    30 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	}

	for _, dt := range tasks {
		if err := sem.Acquire(ctx, 1); err != nil {
			return nil, fmt.Errorf("acquire semaphore: %w", err)
		}

		task := agent.Task{
			ID:              dt.ID,
			Description:     dt.Description,
			WorkDir:         plan.WorkDir,
			ValidateCommand: plan.ValidateCommand,
		}

		agentCtx := workflow.WithActivityOptions(ctx, agentOpts)
		future := workflow.ExecuteActivity(agentCtx, RunAgentActivity, task, plan.OllamaURL, plan.Model, plan.OllamaToken, plan.MaxTokens, plan.Provider)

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

const decomposePrompt = `You are a task decomposition engine. Given a freeform markdown plan, extract the discrete, actionable coding tasks from it.

Return ONLY a JSON array of objects, each with "id" and "description" fields. Example:
[
  {"id": "task-1", "description": "Create the user model with email and password fields"},
  {"id": "task-2", "description": "Add JWT middleware to the HTTP router"}
]

Rules:
- Each task should be a self-contained unit of work that one coding agent can complete
- Use sequential IDs: task-1, task-2, etc.
- The description should be specific enough for an agent to act on without the full plan
- If the plan is simple enough for a single task, return an array with one item
- Return ONLY valid JSON, no markdown fences or explanation`

// DecomposePlanActivity uses the LLM to extract discrete tasks from a markdown plan.
func DecomposePlanActivity(ctx context.Context, markdown, ollamaURL, model, token string, maxTokens int, provider string) ([]DecomposedTask, error) {
	client := ollama.NewClient(ollamaURL, model, token, maxTokens, provider)

	messages := []ollama.Message{
		{Role: "system", Content: decomposePrompt},
		{Role: "user", Content: markdown},
	}

	resp, err := client.Chat(ctx, messages, nil)
	if err != nil {
		return nil, fmt.Errorf("ollama decompose: %w", err)
	}

	content := strings.TrimSpace(resp.Message.Content)
	// Strip markdown code fences if present.
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var tasks []DecomposedTask
	if err := json.Unmarshal([]byte(content), &tasks); err != nil {
		return nil, fmt.Errorf("parse decomposition (raw: %s): %w", content, err)
	}

	if len(tasks) == 0 {
		return nil, fmt.Errorf("decomposition produced zero tasks")
	}

	return tasks, nil
}

// RunAgentActivity runs a single agent to completion.
func RunAgentActivity(ctx context.Context, task agent.Task, ollamaURL, model, token string, maxTokens int, provider string) (agent.Result, error) {
	// Send heartbeats so Temporal doesn't kill us during long LLM calls.
	// HeartbeatTimeout is 30s; we beat every 10s to stay well within that.
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				activity.RecordHeartbeat(ctx, "agent running")
			}
		}
	}()

	client := ollama.NewClient(ollamaURL, model, token, maxTokens, provider)
	return agent.Run(ctx, client, task), nil
}
