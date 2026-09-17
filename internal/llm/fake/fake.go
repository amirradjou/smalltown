// Package fake is an offline llm.Client. It answers any request with output
// that is valid for the request's schema, chosen deterministically from the
// seed and the request itself, so tests and dry runs need no model and
// reproduce exactly. Handlers can override individual schemas with smarter
// behaviour.
package fake

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"strings"

	"github.com/amirradjou/smalltown/internal/llm"
)

// Handler produces the value for one named schema. It returns something
// json.Marshal can encode.
type Handler func(req llm.Request, rng *rand.Rand) (any, error)

// Client is the fake backend.
type Client struct {
	Seed     uint64
	Handlers map[string]Handler
}

// New returns a fake client with the given seed.
func New(seed uint64) *Client {
	return &Client{Seed: seed, Handlers: map[string]Handler{}}
}

// Complete implements llm.Client.
func (c *Client) Complete(_ context.Context, req llm.Request) (llm.Response, error) {
	rng := c.rng(req)
	usage := llm.Usage{
		InputTokens:  approxTokens(req.Prefix) + approxTokens(req.System) + approxMessages(req.Messages),
		OutputTokens: 40,
	}
	if req.Output == nil {
		return llm.Response{Text: sentence(rng), Usage: usage}, nil
	}
	var v any
	var err error
	if h, ok := c.Handlers[req.Output.Name]; ok {
		v, err = h(req, rng)
	} else {
		v, err = generate(req.Output.Schema, rng, 0)
	}
	if err != nil {
		return llm.Response{}, err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return llm.Response{}, err
	}
	return llm.Response{JSON: b, Usage: usage}, nil
}

func (c *Client) rng(req llm.Request) *rand.Rand {
	h := fnv.New64a()
	h.Write([]byte(req.Hash()))
	return rand.New(rand.NewPCG(c.Seed, h.Sum64()))
}

// generate walks a JSON schema and produces a random valid value.
func generate(schema map[string]any, rng *rand.Rand, depth int) (any, error) {
	if depth > 8 {
		return nil, fmt.Errorf("fake: schema nested too deep")
	}
	if vals, ok := schema["enum"].([]string); ok && len(vals) > 0 {
		return vals[rng.IntN(len(vals))], nil
	}
	if vals, ok := schema["enum"].([]any); ok && len(vals) > 0 {
		return vals[rng.IntN(len(vals))], nil
	}
	switch schema["type"] {
	case "object":
		out := map[string]any{}
		props, _ := schema["properties"].(map[string]any)
		for _, k := range sortedKeys(props) {
			sub, _ := props[k].(map[string]any)
			v, err := generate(sub, rng, depth+1)
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	case "array":
		items, _ := schema["items"].(map[string]any)
		n := 1 + rng.IntN(3)
		out := make([]any, 0, n)
		for i := 0; i < n; i++ {
			v, err := generate(items, rng, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case "string":
		return sentence(rng), nil
	case "integer":
		return 1 + rng.IntN(10), nil
	case "number":
		return rng.Float64(), nil
	case "boolean":
		return rng.IntN(2) == 1, nil
	default:
		return nil, fmt.Errorf("fake: unsupported schema type %v", schema["type"])
	}
}

var words = strings.Fields(`morning bread river quiet rain ledger favour weather debt garden
tea bridge gossip bench notebook coffee silence promise letter window`)

func sentence(rng *rand.Rand) string {
	n := 3 + rng.IntN(4)
	parts := make([]string, n)
	for i := range parts {
		parts[i] = words[rng.IntN(len(words))]
	}
	s := strings.Join(parts, " ")
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

func approxTokens(s string) int { return (len(s) + 3) / 4 }

func approxMessages(ms []llm.Message) int {
	n := 0
	for _, m := range ms {
		n += approxTokens(m.Text)
	}
	return n
}
