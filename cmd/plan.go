package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nanvenomous/hew/internal/db"
	"github.com/nanvenomous/hew/internal/ollama"
)

const planSystemPrompt = `You are a senior software architect helping plan a coding task.
Given the user's description and the project's file tree, produce a clear markdown plan that breaks the work into logical steps.
Keep it concise and actionable. Write freeform markdown — no rigid template needed.
Focus on what needs to happen and in what order. If steps can be done in parallel, say so.
Reference actual files and directories from the project when relevant.`

const planInteractiveSystem = `You are a senior software architect helping the user plan a coding task interactively.
You have access to the project's file tree for context.
Ask clarifying questions, suggest approaches, and help refine the plan.
When the user is satisfied, produce the final plan as clear, concise markdown.
Keep the conversation focused and productive.`

var planCmd = &cobra.Command{
	Use:   "plan [description...]",
	Short: "Create a plan — quick from args, or interactive with -i",
	Long: `Create a plan for the current directory and save it to the database.

Quick mode (default): pass a description and the LLM generates a plan.
  hew plan "add user authentication with JWT"

Interactive mode: have a conversation with the LLM to refine the plan.
  hew plan -i

Import a markdown file as a plan:
  hew plan import plan.md`,
	RunE: func(cmd *cobra.Command, args []string) error {
		interactive, _ := cmd.Flags().GetBool("interactive")
		name, _ := cmd.Flags().GetString("name")

		workspace := getWorkspace()
		tree := fileTree(workspace, 200)
		client := ollama.NewClient(ollamaAddr, ollamaModel, ollamaToken)

		if interactive {
			return runInteractivePlan(client, name, workspace, tree)
		}

		if len(args) == 0 {
			return fmt.Errorf("provide a description, or use -i for interactive mode")
		}

		description := strings.Join(args, " ")
		if name == "" {
			name = truncate(description, 60)
		}
		return runQuickPlan(client, description, name, workspace, tree)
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

	resp, err := client.ChatStream(messages, func(token string) {
		fmt.Print(token)
	})
	if err != nil {
		return fmt.Errorf("ollama: %w", err)
	}
	fmt.Println()

	return savePlan(name, resp.Message.Content, workspace)
}

func runInteractivePlan(client *ollama.Client, name, workspace, tree string) error {
	fmt.Println("interactive planning mode — type your goal to start, /done to finalize, /quit to abort")
	fmt.Println()

	messages := []ollama.Message{
		{Role: "system", Content: planInteractiveSystem},
		{Role: "user", Content: buildContext(workspace, tree)},
		{Role: "assistant", Content: "I can see the project structure. What would you like to build?"},
	}

	scanner := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print("you> ")
		if !scanner.Scan() {
			break
		}
		input := strings.TrimSpace(scanner.Text())

		if input == "/quit" {
			fmt.Println("aborted")
			return nil
		}

		if input == "/done" {
			return finalizePlan(client, messages, name, workspace)
		}

		if input == "" {
			continue
		}

		messages = append(messages, ollama.Message{Role: "user", Content: input})

		fmt.Print("hew> ")
		resp, err := client.ChatStream(messages, func(token string) {
			fmt.Print(token)
		})
		if err != nil {
			return fmt.Errorf("ollama: %w", err)
		}
		fmt.Println()
		fmt.Println()

		messages = append(messages, resp.Message)
	}

	return scanner.Err()
}

func finalizePlan(client *ollama.Client, messages []ollama.Message, name, workspace string) error {
	fmt.Println()
	fmt.Println("finalizing plan...")

	messages = append(messages, ollama.Message{
		Role: "user",
		Content: "Now produce the final plan as clean markdown. " +
			"Include everything we discussed. This will be saved as the plan file.",
	})

	fmt.Print("hew> ")
	resp, err := client.ChatStream(messages, func(token string) {
		fmt.Print(token)
	})
	if err != nil {
		return fmt.Errorf("ollama: %w", err)
	}
	fmt.Println()

	if name == "" {
		name = "interactive plan"
	}

	return savePlan(name, resp.Message.Content, workspace)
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

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

func init() {
	planCmd.PersistentFlags().StringP("name", "n", "", "Name for the plan (default: derived from description)")
	planCmd.Flags().BoolP("interactive", "i", false, "Interactive planning mode")
	planCmd.AddCommand(planImportCmd)
	rootCmd.AddCommand(planCmd)
}
