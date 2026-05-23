package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/nanvenomous/hew/internal/config"
)

// DefaultMaxTokens caps tokens generated per LLM response. Prevents runaway generation.
type Client struct {
	BaseURL   string
	Model     string
	Token     string
	MaxTokens int
	Provider  string
	HTTP      *http.Client
}

func NewClient(baseURL, model, token string, maxTokens int, provider string) *Client {
	return &Client{
		BaseURL:   baseURL,
		Model:     model,
		Token:     token,
		MaxTokens: maxTokens,
		Provider:  provider,
		HTTP:      &http.Client{Timeout: 5 * time.Minute},
	}
}

func (c *Client) provider() string {
	provider, err := config.NormalizeProvider(c.Provider)
	if err != nil {
		return c.Provider
	}
	return provider
}

func (c *Client) newRequest(ctx context.Context, path string, body []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		strings.TrimRight(c.BaseURL, "/")+path,
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	return req, nil
}

// Chat sends a chat completion request with optional tool definitions.
// If the model hits the token limit, it retries once with unlimited tokens.
func (c *Client) Chat(ctx context.Context, messages []Message, tools []Tool) (*ChatResponse, error) {
	resp, err := c.chat(ctx, messages, tools, c.MaxTokens)
	if err != nil {
		return nil, err
	}
	if resp.DoneReason == "length" {
		return c.chat(ctx, messages, tools, -1)
	}
	return resp, nil
}

func (c *Client) chat(ctx context.Context, messages []Message, tools []Tool, maxTokens int) (*ChatResponse, error) {
	switch c.provider() {
	case config.ProviderOllama:
		return c.chatOllama(ctx, messages, tools, maxTokens)
	case config.ProviderOpenAI:
		return c.chatOpenAI(ctx, messages, tools, maxTokens)
	default:
		return nil, fmt.Errorf("unsupported provider: %s", c.Provider)
	}
}

func (c *Client) chatOllama(ctx context.Context, messages []Message, tools []Tool, maxTokens int) (*ChatResponse, error) {
	req := ChatRequest{
		Model:    c.Model,
		Messages: messages,
		Stream:   false,
	}
	if len(tools) > 0 {
		req.Tools = tools
	}
	if maxTokens != 0 {
		req.Options = &Options{NumPredict: maxTokens}
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := c.newRequest(ctx, "/api/chat", body)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	httpResp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ollama request: %w", err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(httpResp.Body)
		return nil, fmt.Errorf("ollama returned %d: %s", httpResp.StatusCode, string(b))
	}

	var chatResp ChatResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&chatResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &chatResp, nil
}

func (c *Client) chatOpenAI(
	ctx context.Context,
	messages []Message,
	tools []Tool,
	maxTokens int,
) (*ChatResponse, error) {
	openAIMessages, err := openAIMessagesFromInternal(messages)
	if err != nil {
		return nil, err
	}

	req := openAIChatRequest{
		Model:    c.Model,
		Messages: openAIMessages,
		Stream:   false,
	}
	if len(tools) > 0 {
		req.Tools = tools
	}
	if maxTokens > 0 {
		req.MaxTokens = &maxTokens
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := c.newRequest(ctx, "/v1/chat/completions", body)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	httpResp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("openai request: %w", err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(httpResp.Body)
		return nil, fmt.Errorf("openai returned %d: %s", httpResp.StatusCode, string(b))
	}

	var openAIResp openAIChatResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&openAIResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if len(openAIResp.Choices) == 0 {
		return nil, fmt.Errorf("decode response: missing choices")
	}

	msg, err := internalMessageFromOpenAI(openAIResp.Choices[0].Message)
	if err != nil {
		return nil, err
	}

	return &ChatResponse{
		Message:    msg,
		Done:       true,
		DoneReason: openAIResp.Choices[0].FinishReason,
	}, nil
}

// ChatStream sends a streaming chat request, calling onToken for each content fragment.
// Returns the complete assembled message when done.
func (c *Client) ChatStream(ctx context.Context, messages []Message, onToken func(string)) (*ChatResponse, error) {
	switch c.provider() {
	case config.ProviderOllama:
		return c.chatStreamOllama(ctx, messages, onToken)
	case config.ProviderOpenAI:
		return c.chatStreamOpenAI(ctx, messages, onToken)
	default:
		return nil, fmt.Errorf("unsupported provider: %s", c.Provider)
	}
}

func (c *Client) chatStreamOllama(ctx context.Context, messages []Message, onToken func(string)) (*ChatResponse, error) {
	req := ChatRequest{
		Model:    c.Model,
		Messages: messages,
		Stream:   true,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := c.newRequest(ctx, "/api/chat", body)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ollama request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ollama returned %d: %s", resp.StatusCode, string(b))
	}

	var fullContent string
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		var chunk ChatResponse
		if err := json.Unmarshal(scanner.Bytes(), &chunk); err != nil {
			continue
		}
		if chunk.Message.Content != "" {
			fullContent += chunk.Message.Content
			if onToken != nil {
				onToken(chunk.Message.Content)
			}
		}
		if chunk.Done {
			return &ChatResponse{
				Message: Message{Role: "assistant", Content: fullContent},
				Done:    true,
			}, nil
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("stream read: %w", err)
	}

	return &ChatResponse{
		Message: Message{Role: "assistant", Content: fullContent},
		Done:    true,
	}, nil
}

func (c *Client) chatStreamOpenAI(
	ctx context.Context,
	messages []Message,
	onToken func(string),
) (*ChatResponse, error) {
	openAIMessages, err := openAIMessagesFromInternal(messages)
	if err != nil {
		return nil, err
	}

	req := openAIChatRequest{
		Model:     c.Model,
		Messages:  openAIMessages,
		Stream:    true,
		MaxTokens: maxTokensPtr(c.MaxTokens),
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := c.newRequest(ctx, "/v1/chat/completions", body)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("openai request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("openai returned %d: %s", resp.StatusCode, string(b))
	}

	var fullContent strings.Builder
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data: ") {
			continue
		}
		payload := strings.TrimPrefix(line, "data: ")
		if payload == "[DONE]" {
			return &ChatResponse{
				Message: Message{Role: "assistant", Content: fullContent.String()},
				Done:    true,
			}, nil
		}

		var chunk openAIChatStreamResponse
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return nil, fmt.Errorf("decode stream chunk: %w", err)
		}
		if len(chunk.Choices) == 0 {
			continue
		}

		delta := chunk.Choices[0].Delta
		if delta.Content != nil {
			fullContent.WriteString(*delta.Content)
			if onToken != nil {
				onToken(*delta.Content)
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("stream read: %w", err)
	}

	return &ChatResponse{
		Message: Message{Role: "assistant", Content: fullContent.String()},
		Done:    true,
	}, nil
}

func maxTokensPtr(maxTokens int) *int {
	if maxTokens <= 0 {
		return nil
	}
	return &maxTokens
}

func openAIMessagesFromInternal(messages []Message) ([]openAIMessage, error) {
	out := make([]openAIMessage, 0, len(messages))
	for _, msg := range messages {
		openAIMessage, err := openAIMessageFromInternal(msg)
		if err != nil {
			return nil, err
		}
		out = append(out, openAIMessage)
	}
	return out, nil
}

func openAIMessageFromInternal(msg Message) (openAIMessage, error) {
	openAIMessage := openAIMessage{
		Role:       msg.Role,
		ToolCallID: msg.ToolCallID,
	}

	if !(msg.Role == "assistant" && len(msg.ToolCalls) > 0 && msg.Content == "") {
		content := msg.Content
		openAIMessage.Content = &content
	}

	if len(msg.ToolCalls) == 0 {
		return openAIMessage, nil
	}

	openAIMessage.ToolCalls = make([]openAIToolCall, 0, len(msg.ToolCalls))
	for _, toolCall := range msg.ToolCalls {
		argsMap := toolCall.Function.Arguments
		if argsMap == nil {
			argsMap = map[string]interface{}{}
		}
		args, err := json.Marshal(argsMap)
		if err != nil {
			return openAIMessage, fmt.Errorf(
				"marshal tool call arguments for %s: %w",
				toolCall.Function.Name,
				err,
			)
		}
		openAIMessage.ToolCalls = append(openAIMessage.ToolCalls, openAIToolCall{
			ID:   toolCall.ID,
			Type: "function",
			Function: openAIToolCallFunction{
				Name:      toolCall.Function.Name,
				Arguments: string(args),
			},
		})
	}

	return openAIMessage, nil
}

func internalMessageFromOpenAI(msg openAIMessage) (Message, error) {
	out := Message{
		Role:       msg.Role,
		ToolCallID: msg.ToolCallID,
	}
	if msg.Content != nil {
		out.Content = *msg.Content
	}
	if len(msg.ToolCalls) == 0 {
		return out, nil
	}

	out.ToolCalls = make([]ToolCall, 0, len(msg.ToolCalls))
	for _, toolCall := range msg.ToolCalls {
		args := map[string]interface{}{}
		if strings.TrimSpace(toolCall.Function.Arguments) != "" {
			if err := json.Unmarshal([]byte(toolCall.Function.Arguments), &args); err != nil {
				return out, fmt.Errorf(
					"decode tool call arguments for %s: %w",
					toolCall.Function.Name,
					err,
				)
			}
		}
		out.ToolCalls = append(out.ToolCalls, ToolCall{
			ID: toolCall.ID,
			Function: ToolCallFunction{
				Name:      toolCall.Function.Name,
				Arguments: args,
			},
		})
	}
	return out, nil
}

type openAIChatRequest struct {
	Model     string          `json:"model"`
	Messages  []openAIMessage `json:"messages"`
	Stream    bool            `json:"stream"`
	Tools     []Tool          `json:"tools,omitempty"`
	MaxTokens *int            `json:"max_tokens,omitempty"`
}

type openAIChatResponse struct {
	Choices []openAIChoice `json:"choices"`
}

type openAIChoice struct {
	Message      openAIMessage `json:"message"`
	FinishReason string        `json:"finish_reason"`
}

type openAIChatStreamResponse struct {
	Choices []openAIStreamChoice `json:"choices"`
}

type openAIStreamChoice struct {
	Delta        openAIMessageDelta `json:"delta"`
	FinishReason *string            `json:"finish_reason"`
}

type openAIMessageDelta struct {
	Content *string `json:"content,omitempty"`
}

type openAIMessage struct {
	Role       string           `json:"role"`
	Content    *string          `json:"content,omitempty"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

type openAIToolCall struct {
	ID       string                 `json:"id,omitempty"`
	Type     string                 `json:"type,omitempty"`
	Function openAIToolCallFunction `json:"function"`
}

type openAIToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}
