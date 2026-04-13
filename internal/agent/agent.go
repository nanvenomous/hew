package agent

import (
	"context"
	"fmt"
	"log"

	"github.com/nanvenomous/hew/internal/ollama"
)

const MaxIterations = 20

// Task is the input to an agent run.
type Task struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	WorkDir     string `json:"work_dir"`
}

// Result is what an agent run produces.
type Result struct {
	TaskID  string `json:"task_id"`
	Summary string `json:"summary"`
	Error   string `json:"error,omitempty"`
}

// Run executes the agent loop: prompt the model, execute tool calls, repeat.
func Run(ctx context.Context, client *ollama.Client, task Task) Result {
	systemPrompt := fmt.Sprintf(
		"You are a coding agent. Complete the following task:\n\n%s\n\n"+
			"Use the provided tools to read files, write files, list directories, and run shell commands. "+
			"The working directory is: %s\n"+
			"When you are done, respond with a summary of what you did. Do not call any more tools.",
		task.Description, task.WorkDir,
	)

	messages := []ollama.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: task.Description},
	}

	tools := ToolDefs()

	for i := 0; i < MaxIterations; i++ {
		if ctx.Err() != nil {
			return Result{TaskID: task.ID, Error: "context cancelled"}
		}

		resp, err := client.Chat(messages, tools)
		if err != nil {
			return Result{TaskID: task.ID, Error: fmt.Sprintf("ollama error: %v", err)}
		}

		msg := resp.Message
		messages = append(messages, msg)

		// No tool calls means the agent is done.
		if len(msg.ToolCalls) == 0 {
			return Result{TaskID: task.ID, Summary: msg.Content}
		}

		// Execute each tool call and feed results back.
		for _, tc := range msg.ToolCalls {
			log.Printf("[agent:%s] tool: %s args: %v", task.ID, tc.Function.Name, tc.Function.Arguments)
			result := ExecTool(tc.Function.Name, tc.Function.Arguments, task.WorkDir)
			messages = append(messages, ollama.Message{
				Role:    "tool",
				Content: result,
			})
		}
	}

	return Result{TaskID: task.ID, Summary: "max iterations reached", Error: "agent hit iteration limit"}
}
