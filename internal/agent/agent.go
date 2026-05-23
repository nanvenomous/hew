package agent

import (
	"context"
	"fmt"
	"log"
	"os/exec"

	"github.com/nanvenomous/hew/internal/ollama"
)

const MaxIterations = 20
const MaxValidationRetries = 3

// Task is the input to an agent run.
type Task struct {
	ID              string `json:"id"`
	Description     string `json:"description"`
	WorkDir         string `json:"work_dir"`
	ValidateCommand string `json:"validate_command,omitempty"`
}

// Result is what an agent run produces.
type Result struct {
	TaskID    string `json:"task_id"`
	Summary   string `json:"summary"`
	Error     string `json:"error,omitempty"`
	Validated bool   `json:"validated"`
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

	if task.ValidateCommand != "" {
		systemPrompt += fmt.Sprintf(
			"\n\nAfter you finish, the workspace will be validated by running: %s\n"+
				"If validation fails, you will see the output and should fix the issues.",
			task.ValidateCommand,
		)
	}

	messages := []ollama.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: task.Description},
	}

	tools := ToolDefs()
	validationAttempts := 0

	for i := 0; i < MaxIterations; i++ {
		if ctx.Err() != nil {
			return Result{TaskID: task.ID, Error: "context cancelled"}
		}

		resp, err := client.Chat(ctx, messages, tools)
		if err != nil {
			return Result{TaskID: task.ID, Error: fmt.Sprintf("llm error: %v", err)}
		}

		msg := resp.Message
		messages = append(messages, msg)

		// No tool calls means the agent thinks it's done.
		if len(msg.ToolCalls) == 0 {
			if task.ValidateCommand == "" {
				return Result{TaskID: task.ID, Summary: msg.Content, Validated: false}
			}

			// Run validation.
			validationAttempts++
			log.Printf("[agent:%s] running validation (attempt %d/%d): %s", task.ID, validationAttempts, MaxValidationRetries, task.ValidateCommand)

			output, err := runValidation(task.ValidateCommand, task.WorkDir)
			if err == nil {
				log.Printf("[agent:%s] validation passed", task.ID)
				return Result{TaskID: task.ID, Summary: msg.Content, Validated: true}
			}

			log.Printf("[agent:%s] validation failed: %v", task.ID, err)

			if validationAttempts >= MaxValidationRetries {
				return Result{
					TaskID:  task.ID,
					Summary: msg.Content,
					Error:   fmt.Sprintf("validation failed after %d attempts: %s", validationAttempts, output),
				}
			}

			// Feed the failure back so the agent can fix it.
			messages = append(messages, ollama.Message{
				Role: "user",
				Content: fmt.Sprintf(
					"Validation failed (attempt %d/%d). Command `%s` output:\n\n%s\n\nPlease fix the issues and try again.",
					validationAttempts, MaxValidationRetries, task.ValidateCommand, output,
				),
			})
			continue
		}

		// Execute each tool call and feed results back.
		for _, tc := range msg.ToolCalls {
			log.Printf("[agent:%s] tool: %s args: %v", task.ID, tc.Function.Name, tc.Function.Arguments)
			result := ExecTool(tc.Function.Name, tc.Function.Arguments, task.WorkDir)
			messages = append(messages, ollama.Message{
				Role:       "tool",
				Content:    result,
				ToolCallID: tc.ID,
			})
		}
	}

	return Result{TaskID: task.ID, Summary: "max iterations reached", Error: "agent hit iteration limit"}
}

// runValidation executes the validate command and returns its output.
func runValidation(command, workDir string) (string, error) {
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir = workDir
	out, err := cmd.CombinedOutput()
	return string(out), err
}
