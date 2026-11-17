// Package llm is the one interface every model call goes through. Backends
// (fake, Ollama, Claude, record/replay) implement Client; the simulation never
// imports a vendor SDK directly.
package llm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"
)

// Tier lets the simulation ask for a cheap or a capable model without naming
// one; each backend maps tiers to concrete models.
type Tier string

const (
	Cheap Tier = "cheap" // routine decisions, importance ratings
	Smart Tier = "smart" // conversations, reflections, digests
)

// Message is one turn of a conversation with the model.
type Message struct {
	Role string `json:"role"` // "user" or "assistant"
	Text string `json:"text"`
}

// Schema names a JSON schema the model must produce. Schema is a plain JSON
// schema object (type: object, additionalProperties: false, required: [...]).
type Schema struct {
	Name   string         `json:"name"`
	Schema map[string]any `json:"schema"`
}

// Request is a single completion request.
//
// Prefix is the stable, shared part of the system prompt (town lore and
// character sheets). It is identical across every call in a run so backends
// that support prompt caching can cache it; System is the per-call part.
type Request struct {
	Prefix    string    `json:"prefix"`
	System    string    `json:"system"`
	Messages  []Message `json:"messages"`
	Output    *Schema   `json:"output,omitempty"`
	MaxTokens int       `json:"max_tokens"`
	Tier      Tier      `json:"tier"`
}

// Response is what a backend returns. JSON is set when the request had an
// Output schema, Text otherwise.
type Response struct {
	Text  string          `json:"text,omitempty"`
	JSON  json.RawMessage `json:"json,omitempty"`
	Usage Usage           `json:"usage"`
}

// Usage is token accounting for one or more calls.
type Usage struct {
	Calls            int `json:"calls"`
	InputTokens      int `json:"input_tokens"`
	OutputTokens     int `json:"output_tokens"`
	CacheReadTokens  int `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int `json:"cache_write_tokens,omitempty"`
}

// Add returns the sum of two usages.
func (u Usage) Add(o Usage) Usage {
	return Usage{
		Calls:            u.Calls + o.Calls,
		InputTokens:      u.InputTokens + o.InputTokens,
		OutputTokens:     u.OutputTokens + o.OutputTokens,
		CacheReadTokens:  u.CacheReadTokens + o.CacheReadTokens,
		CacheWriteTokens: u.CacheWriteTokens + o.CacheWriteTokens,
	}
}

// Client completes requests.
type Client interface {
	Complete(ctx context.Context, req Request) (Response, error)
}

// Hash returns a stable digest of the request, used to match recorded calls
// on replay. It covers everything that influences the model's answer.
func (r Request) Hash() string {
	b, _ := json.Marshal(r)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// Decode unmarshals the structured part of a response into v.
func (r Response) Decode(v any) error { return json.Unmarshal(r.JSON, v) }

// Meter wraps a Client and accumulates usage per tier. Safe for concurrent use.
type Meter struct {
	Client Client
	mu     sync.Mutex
	byTier map[Tier]Usage
}

// NewMeter wraps c.
func NewMeter(c Client) *Meter { return &Meter{Client: c, byTier: map[Tier]Usage{}} }

// Complete forwards to the wrapped client and records its usage.
func (m *Meter) Complete(ctx context.Context, req Request) (Response, error) {
	resp, err := m.Client.Complete(ctx, req)
	if err != nil {
		return resp, err
	}
	u := resp.Usage
	u.Calls = 1
	m.mu.Lock()
	m.byTier[req.Tier] = m.byTier[req.Tier].Add(u)
	m.mu.Unlock()
	return resp, nil
}

// Usage returns the accumulated usage for one tier.
func (m *Meter) Usage(t Tier) Usage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.byTier[t]
}

// Total returns the accumulated usage across all tiers.
func (m *Meter) Total() Usage {
	m.mu.Lock()
	defer m.mu.Unlock()
	var t Usage
	for _, u := range m.byTier {
		t = t.Add(u)
	}
	return t
}

// Reset zeroes the counters and returns what they held.
func (m *Meter) Reset() map[Tier]Usage {
	m.mu.Lock()
	defer m.mu.Unlock()
	old := m.byTier
	m.byTier = map[Tier]Usage{}
	return old
}
