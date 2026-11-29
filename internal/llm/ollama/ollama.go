// Package ollama is an llm.Client over a local Ollama server's /api/chat,
// using its structured-output support (format = JSON schema) for schemas.
package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/amirradjou/smalltown/internal/llm"
)

// DefaultHost is used when OLLAMA_HOST is unset.
const DefaultHost = "http://localhost:11434"

// Client talks to one Ollama server. Models maps each tier to a model name;
// a missing tier falls back to the cheap model.
type Client struct {
	Host   string
	Models map[llm.Tier]string
	// Seed makes generation reproducible for a given prompt (0 = random).
	Seed        int
	Temperature float64
	HTTP        *http.Client
}

// New returns a client for host (empty = $OLLAMA_HOST or DefaultHost) with
// the same model for every tier.
func New(host, model string) *Client {
	if host == "" {
		host = os.Getenv("OLLAMA_HOST")
	}
	if host == "" {
		host = DefaultHost
	}
	if !strings.HasPrefix(host, "http") {
		host = "http://" + host
	}
	return &Client{
		Host:        strings.TrimRight(host, "/"),
		Models:      map[llm.Tier]string{llm.Cheap: model, llm.Smart: model},
		Temperature: 0.8,
		// A local model on a busy CPU can take several minutes for one long
		// call (the digest reads the whole day), so the limit is generous.
		HTTP: &http.Client{Timeout: 15 * time.Minute},
	}
}

type chatRequest struct {
	Model    string         `json:"model"`
	Messages []chatMessage  `json:"messages"`
	Stream   bool           `json:"stream"`
	Format   map[string]any `json:"format,omitempty"`
	Options  map[string]any `json:"options,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
	Done            bool   `json:"done"`
	DoneReason      string `json:"done_reason"`
	PromptEvalCount int    `json:"prompt_eval_count"`
	EvalCount       int    `json:"eval_count"`
	Error           string `json:"error"`
}

// Complete implements llm.Client.
func (c *Client) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	model := c.Models[req.Tier]
	if model == "" {
		model = c.Models[llm.Cheap]
	}
	if model == "" {
		return llm.Response{}, fmt.Errorf("ollama: no model configured")
	}
	msgs := []chatMessage{{Role: "system", Content: req.Prefix + "\n\n" + req.System}}
	for _, m := range req.Messages {
		msgs = append(msgs, chatMessage{Role: m.Role, Content: m.Text})
	}
	body := chatRequest{
		Model:    model,
		Messages: msgs,
		Options:  map[string]any{"temperature": c.Temperature},
	}
	if req.MaxTokens > 0 {
		body.Options["num_predict"] = req.MaxTokens
	}
	if c.Seed != 0 {
		body.Options["seed"] = c.Seed
	}
	if req.Output != nil {
		body.Format = req.Output.Schema
	}
	b, err := json.Marshal(body)
	if err != nil {
		return llm.Response{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Host+"/api/chat", bytes.NewReader(b))
	if err != nil {
		return llm.Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return llm.Response{}, fmt.Errorf("ollama: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return llm.Response{}, fmt.Errorf("ollama: %w", err)
	}
	var out chatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return llm.Response{}, fmt.Errorf("ollama: %s: %s", resp.Status, truncate(string(raw)))
	}
	if resp.StatusCode != http.StatusOK || out.Error != "" {
		return llm.Response{}, fmt.Errorf("ollama: %s: %s", resp.Status, out.Error)
	}
	res := llm.Response{Usage: llm.Usage{InputTokens: out.PromptEvalCount, OutputTokens: out.EvalCount}}
	content := strings.TrimSpace(out.Message.Content)
	if req.Output == nil {
		res.Text = content
		return res, nil
	}
	if out.DoneReason == "length" {
		return llm.Response{}, fmt.Errorf("ollama: %s output truncated at %d tokens", req.Output.Name, req.MaxTokens)
	}
	if !json.Valid([]byte(content)) {
		return llm.Response{}, fmt.Errorf("ollama: %s: model returned invalid JSON: %s", req.Output.Name, truncate(content))
	}
	res.JSON = json.RawMessage(content)
	return res, nil
}

func truncate(s string) string {
	if len(s) > 200 {
		return s[:197] + "..."
	}
	return s
}
