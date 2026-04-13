package agent

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/nanvenomous/hew/internal/ollama"
)

// ToolDefs returns the tool definitions the agent exposes to the model.
func ToolDefs() []ollama.Tool {
	return []ollama.Tool{
		{
			Type: "function",
			Function: ollama.ToolFunction{
				Name:        "read_file",
				Description: "Read the contents of a file at the given path.",
				Parameters: map[string]interface{}{
					"type":     "object",
					"required": []string{"path"},
					"properties": map[string]interface{}{
						"path": map[string]interface{}{
							"type":        "string",
							"description": "Absolute or relative file path to read.",
						},
					},
				},
			},
		},
		{
			Type: "function",
			Function: ollama.ToolFunction{
				Name:        "write_file",
				Description: "Write content to a file, creating directories as needed.",
				Parameters: map[string]interface{}{
					"type":     "object",
					"required": []string{"path", "content"},
					"properties": map[string]interface{}{
						"path": map[string]interface{}{
							"type":        "string",
							"description": "File path to write to.",
						},
						"content": map[string]interface{}{
							"type":        "string",
							"description": "Content to write.",
						},
					},
				},
			},
		},
		{
			Type: "function",
			Function: ollama.ToolFunction{
				Name:        "list_files",
				Description: "List files in a directory.",
				Parameters: map[string]interface{}{
					"type":     "object",
					"required": []string{"path"},
					"properties": map[string]interface{}{
						"path": map[string]interface{}{
							"type":        "string",
							"description": "Directory path to list.",
						},
					},
				},
			},
		},
		{
			Type: "function",
			Function: ollama.ToolFunction{
				Name:        "shell",
				Description: "Run a shell command and return its combined stdout+stderr output.",
				Parameters: map[string]interface{}{
					"type":     "object",
					"required": []string{"command"},
					"properties": map[string]interface{}{
						"command": map[string]interface{}{
							"type":        "string",
							"description": "The shell command to execute.",
						},
					},
				},
			},
		},
	}
}

// ExecTool dispatches a tool call and returns the result string.
func ExecTool(name string, args map[string]interface{}, workDir string) string {
	switch name {
	case "read_file":
		return execReadFile(args, workDir)
	case "write_file":
		return execWriteFile(args, workDir)
	case "list_files":
		return execListFiles(args, workDir)
	case "shell":
		return execShell(args, workDir)
	default:
		return fmt.Sprintf("unknown tool: %s", name)
	}
}

func resolvePath(raw string, workDir string) string {
	if filepath.IsAbs(raw) {
		return raw
	}
	return filepath.Join(workDir, raw)
}

func execReadFile(args map[string]interface{}, workDir string) string {
	path, _ := args["path"].(string)
	if path == "" {
		return "error: path is required"
	}
	data, err := os.ReadFile(resolvePath(path, workDir))
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return string(data)
}

func execWriteFile(args map[string]interface{}, workDir string) string {
	path, _ := args["path"].(string)
	content, _ := args["content"].(string)
	if path == "" {
		return "error: path is required"
	}
	full := resolvePath(path, workDir)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return fmt.Sprintf("error creating dirs: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return fmt.Sprintf("wrote %d bytes to %s", len(content), path)
}

func execListFiles(args map[string]interface{}, workDir string) string {
	path, _ := args["path"].(string)
	if path == "" {
		path = "."
	}
	entries, err := os.ReadDir(resolvePath(path, workDir))
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	var names []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			name += "/"
		}
		names = append(names, name)
	}
	return strings.Join(names, "\n")
}

func execShell(args map[string]interface{}, workDir string) string {
	command, _ := args["command"].(string)
	if command == "" {
		return "error: command is required"
	}
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir = workDir
	out, err := cmd.CombinedOutput()
	result := string(out)
	if err != nil {
		result += fmt.Sprintf("\nexit error: %v", err)
	}
	return result
}
