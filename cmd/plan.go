package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nanvenomous/hew/internal/db"
	"github.com/nanvenomous/hew/internal/ollama"
)

const planSystemPrompt = `You are a senior software architect helping plan a coding task.
Given the user's description and the project's file tree, produce a clear markdown plan that breaks the work into logical steps.
Keep it concise and actionable. Focus on what needs to happen and in what order. If steps can be done in parallel, say so.
Reference actual files and directories from the project when relevant.

Always begin the plan with a single "# Title" line: a concise 3-6 word name for the task (e.g. "# Add JWT Authentication").`

var planCmd = &cobra.Command{
	Use:   "plan",
	Short: "Create a plan interactively, or pass -m for a quick one-liner",
	Long: `Create a plan for the current directory.

Interactive (default): collaborate with the agent to build and refine the plan.
  hew plan

Quick: generate and save immediately from a one-line description.
  hew plan -m "add user authentication with JWT"

Import a markdown file as a plan:
  hew plan import plan.md`,
	RunE: func(cmd *cobra.Command, args []string) error {
		message, _ := cmd.Flags().GetString("message")
		name, _ := cmd.Flags().GetString("name")

		workspace := getWorkspace()
		tree := fileTree(workspace, 200)
		client := ollama.NewClient(ollamaAddr, ollamaModel, ollamaToken, maxTokens, provider)

		if message != "" {
			return runQuickPlan(client, message, name, workspace, tree)
		}

		return runRevisionLoop(client, name, workspace, tree)
	},
}

var planImportCmd = &cobra.Command{
	Use:   "import [file]",
	Short: "Import a markdown file as a plan",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name, _ := cmd.Flags().GetString("name")

		data, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}

		if name == "" {
			name = args[0]
		}

		return savePlan(name, string(data), getWorkspace())
	},
}

func buildContext(workspace, tree string) string {
	return fmt.Sprintf("Project directory: %s\n\nFile tree:\n```\n%s\n```", workspace, tree)
}

func runQuickPlan(client *ollama.Client, description, name, workspace, tree string) error {
	fmt.Printf("generating plan for: %s\n\n", description)

	messages := []ollama.Message{
		{Role: "system", Content: planSystemPrompt},
		{Role: "user", Content: buildContext(workspace, tree) + "\n\nTask: " + description},
	}

	resp, err := client.ChatStream(context.Background(), messages, func(token string) {
		fmt.Print(token)
	})
	if err != nil {
		return fmt.Errorf("llm: %w", err)
	}
	fmt.Println()

	if name == "" {
		name = extractTitle(resp.Message.Content)
	}
	if name == "" {
		name = truncate(description, 60)
	}
	return savePlan(name, resp.Message.Content, workspace)
}

func runRevisionLoop(client *ollama.Client, name, workspace, tree string) error {
	scanner := bufio.NewScanner(os.Stdin)

	fmt.Print("what would you like to build? > ")
	if !scanner.Scan() {
		return scanner.Err()
	}
	description := strings.TrimSpace(scanner.Text())
	if description == "" {
		return fmt.Errorf("no description provided")
	}

	messages := []ollama.Message{
		{Role: "system", Content: planSystemPrompt},
		{Role: "user", Content: buildContext(workspace, tree) + "\n\nTask: " + description},
	}

	fmt.Println()
	resp, err := client.ChatStream(context.Background(), messages, func(token string) {
		fmt.Print(token)
	})
	if err != nil {
		return fmt.Errorf("llm: %w", err)
	}
	fmt.Println()
	messages = append(messages, resp.Message)

	resolveName := func(content string) string {
		if name != "" {
			return name
		}
		if t := extractTitle(content); t != "" {
			return t
		}
		return truncate(description, 60)
	}

	for {
		fmt.Print("\nfeedback (enter to accept, /edit, /quit): ")
		if !scanner.Scan() {
			break
		}
		input := strings.TrimSpace(scanner.Text())

		switch input {
		case "":
			return savePlan(resolveName(resp.Message.Content), resp.Message.Content, workspace)
		case "/quit":
			fmt.Println("aborted")
			return nil
		case "/edit":
			edited, err := openInEditor(resp.Message.Content)
			if err != nil {
				return err
			}
			return savePlan(resolveName(edited), edited, workspace)
		default:
			messages = append(messages, ollama.Message{
				Role:    "user",
				Content: "Revise the plan based on this feedback, and produce the complete updated plan:\n\n" + input,
			})
			fmt.Println()
			resp, err = client.ChatStream(context.Background(), messages, func(token string) {
				fmt.Print(token)
			})
			if err != nil {
				return fmt.Errorf("llm: %w", err)
			}
			fmt.Println()
			messages = append(messages, resp.Message)
		}
	}

	return scanner.Err()
}

func openInEditor(content string) (string, error) {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}

	f, err := os.CreateTemp("", "hew-plan-*.md")
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	defer os.Remove(f.Name())

	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return "", fmt.Errorf("write temp file: %w", err)
	}
	f.Close()

	cmd := exec.Command(editor, f.Name())
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("editor: %w", err)
	}

	data, err := os.ReadFile(f.Name())
	if err != nil {
		return "", fmt.Errorf("read edited file: %w", err)
	}

	return string(data), nil
}

func savePlan(name, content, workspace string) error {
	conn, err := openDB()
	if err != nil {
		return fmt.Errorf("connect to db: %w", err)
	}
	defer conn.Close()

	q := db.New(conn)
	plan, err := q.CreatePlan(context.Background(), db.CreatePlanParams{
		Name:      name,
		Content:   content,
		Workspace: workspace,
	})
	if err != nil {
		return fmt.Errorf("save plan: %w", err)
	}

	fmt.Printf("\nsaved plan #%d: %s\n", plan.ID, plan.Name)
	return nil
}

func extractTitle(content string) string {
	for _, line := range strings.SplitN(content, "\n", 10) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimPrefix(line, "# ")
		}
	}
	return ""
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

func init() {
	planCmd.PersistentFlags().StringP("name", "n", "", "Name for the plan (default: derived from description)")
	planCmd.Flags().StringP("message", "m", "", "Quick plan: generate from a one-line description and save immediately")
	planCmd.AddCommand(planImportCmd)
	rootCmd.AddCommand(planCmd)
}
