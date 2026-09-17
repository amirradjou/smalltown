package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/amirradjou/smalltown/internal/llm"
)

// DefaultImportance is used when the model's ratings cannot be applied.
const DefaultImportance = 3

// ErrRatingMismatch is returned by Flush when the model returned the wrong
// number of scores; the memories are still written with DefaultImportance.
var ErrRatingMismatch = errors.New("importance rating: score count mismatch")

// Pending returns how many observations are waiting to be rated.
func (a *Agent) Pending() int { return len(a.pending) }

// Flush rates every pending observation for importance in one model call
// and writes them to memory. It returns the number of memories written.
func (a *Agent) Flush(ctx context.Context) (int, error) {
	if len(a.pending) == 0 {
		return 0, nil
	}
	batch := a.pending
	a.pending = nil

	var b strings.Builder
	fmt.Fprintf(&b, "You are %s.\n", a.Char.Name)
	fmt.Fprintf(&b, "Rate how important each of the following memories is to %s on a scale from 1 to 10, where 1 is purely mundane (wiping a table, seeing a regular customer) and 10 is life-changing (a death, a confession, a betrayal). Return exactly %d scores, in order.\n\n", a.Char.Name, len(batch))
	for i, m := range batch {
		fmt.Fprintf(&b, "%d. %s\n", i+1, m.Text)
	}
	req := llm.Request{
		Prefix:    a.Prefix,
		System:    b.String(),
		Messages:  []llm.Message{{Role: "user", Text: "Rate them."}},
		Output:    rateSchema,
		MaxTokens: 200,
		Tier:      llm.Cheap,
	}
	resp, err := a.Client.Complete(ctx, req)
	if err != nil {
		return 0, fmt.Errorf("rate %s: %w", a.Char.Name, err)
	}
	var out struct {
		Scores []int `json:"scores"`
	}
	if err := resp.Decode(&out); err != nil {
		return 0, fmt.Errorf("rate %s: bad JSON: %w", a.Char.Name, err)
	}
	var rateErr error
	if len(out.Scores) != len(batch) {
		rateErr = fmt.Errorf("%w: %s got %d for %d memories", ErrRatingMismatch, a.Char.Name, len(out.Scores), len(batch))
	}
	for i, m := range batch {
		m.Importance = DefaultImportance
		if rateErr == nil {
			m.Importance = out.Scores[i] // Add clamps to 1–10
		}
		if _, err := a.Memory.Add(ctx, m); err != nil {
			return i, err
		}
	}
	return len(batch), rateErr
}

var rateSchema = &llm.Schema{Name: "rate_importance", Schema: llm.Object(map[string]any{
	"scores": llm.Array("one integer from 1 to 10 per memory, in order", llm.Int("importance")),
})}
