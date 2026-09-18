// Package claude is an llm.Client over the Anthropic Messages API. The shared
// request Prefix goes in a cached system block so a run pays for the town
// lore and character sheets once per cache window, and schemas are enforced
// with structured outputs (output_config.format).
package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/amirradjou/smalltown/internal/llm"
)

// Default models per tier.
const (
	DefaultCheapModel = "claude-haiku-4-5"
	DefaultSmartModel = "claude-opus-5"
)

// Client is the Anthropic backend. Models maps tiers to model ids; Effort
// maps tiers to an output_config effort level (empty = the API default).
type Client struct {
	api    anthropic.Client
	Models map[llm.Tier]string
	Effort map[llm.Tier]anthropic.OutputConfigEffort
}

// New returns a client that reads credentials the way the SDK does
// (ANTHROPIC_API_KEY, or an `ant auth login` profile). Extra options are
// passed to the SDK, e.g. option.WithBaseURL for tests.
func New(opts ...option.RequestOption) *Client {
	return &Client{
		api:    anthropic.NewClient(opts...),
		Models: map[llm.Tier]string{llm.Cheap: DefaultCheapModel, llm.Smart: DefaultSmartModel},
		// The sim's calls are short, well-specified JSON tasks: low effort
		// keeps adaptive thinking on while spending little on it.
		Effort: map[llm.Tier]anthropic.OutputConfigEffort{llm.Smart: anthropic.OutputConfigEffortLow},
	}
}

// Complete implements llm.Client.
func (c *Client) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	model := c.Models[req.Tier]
	if model == "" {
		model = c.Models[llm.Cheap]
	}
	if model == "" {
		return llm.Response{}, errors.New("claude: no model configured")
	}
	maxTokens := int64(req.MaxTokens)
	if maxTokens <= 0 {
		maxTokens = 1024
	}
	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(model),
		MaxTokens: maxTokens,
		System: []anthropic.TextBlockParam{
			{Text: req.Prefix, CacheControl: anthropic.NewCacheControlEphemeralParam()},
			{Text: req.System},
		},
	}
	for _, m := range req.Messages {
		switch m.Role {
		case "assistant":
			params.Messages = append(params.Messages, anthropic.NewAssistantMessage(anthropic.NewTextBlock(m.Text)))
		default:
			params.Messages = append(params.Messages, anthropic.NewUserMessage(anthropic.NewTextBlock(m.Text)))
		}
	}
	if req.Output != nil {
		params.OutputConfig.Format = anthropic.JSONOutputFormatParam{Schema: req.Output.Schema}
	}
	if effort := c.Effort[req.Tier]; effort != "" {
		params.OutputConfig.Effort = effort
	}

	msg, err := c.api.Messages.New(ctx, params)
	if err != nil {
		var apierr *anthropic.Error
		if errors.As(err, &apierr) {
			return llm.Response{}, fmt.Errorf("claude: %s (%d): %w", model, apierr.StatusCode, err)
		}
		return llm.Response{}, fmt.Errorf("claude: %w", err)
	}
	res := llm.Response{Usage: llm.Usage{
		InputTokens:      int(msg.Usage.InputTokens),
		OutputTokens:     int(msg.Usage.OutputTokens),
		CacheReadTokens:  int(msg.Usage.CacheReadInputTokens),
		CacheWriteTokens: int(msg.Usage.CacheCreationInputTokens),
	}}
	switch msg.StopReason {
	case anthropic.StopReasonRefusal:
		return llm.Response{}, fmt.Errorf("claude: request refused (%s)", msg.StopDetails.Category)
	case anthropic.StopReasonMaxTokens:
		if req.Output != nil {
			return llm.Response{}, fmt.Errorf("claude: %s output truncated at %d tokens", req.Output.Name, maxTokens)
		}
	}
	var text strings.Builder
	for _, block := range msg.Content {
		if t, ok := block.AsAny().(anthropic.TextBlock); ok {
			text.WriteString(t.Text)
		}
	}
	content := strings.TrimSpace(text.String())
	if req.Output == nil {
		res.Text = content
		return res, nil
	}
	if !json.Valid([]byte(content)) {
		return llm.Response{}, fmt.Errorf("claude: %s: model returned invalid JSON: %.200s", req.Output.Name, content)
	}
	res.JSON = json.RawMessage(content)
	return res, nil
}
