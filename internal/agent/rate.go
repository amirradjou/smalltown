package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/amirradjou/smalltown/internal/llm"
	"github.com/amirradjou/smalltown/internal/memory"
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
	// Memories that already carry an importance (news) are not rated.
	var toRate []int
	for i, m := range batch {
		if m.Importance == 0 {
			toRate = append(toRate, i)
		}
	}
	scores, rateErr := a.rate(ctx, batch, toRate)
	if scores == nil && rateErr != nil && !errors.Is(rateErr, ErrRatingMismatch) {
		return 0, rateErr
	}
	for j, i := range toRate {
		batch[i].Importance = DefaultImportance
		if scores != nil {
			batch[i].Importance = scores[j] // Add clamps to 1–10
		}
	}
	for i, m := range batch {
		if _, err := a.Memory.Add(ctx, m); err != nil {
			return i, err
		}
	}
	return len(batch), rateErr
}

// rate asks the model for the importance of batch[i] for each i in idx, in
// one call. It returns nil scores (and ErrRatingMismatch) when the count is
// wrong, and no call is made when idx is empty.
func (a *Agent) rate(ctx context.Context, batch []memory.Memory, idx []int) ([]int, error) {
	if len(idx) == 0 {
		return nil, nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "You are %s.\n", a.Char.Name)
	fmt.Fprintf(&b, "Rate how important each of the following memories is to %s on a scale from 1 to 10, where 1 is purely mundane (wiping a table, seeing a regular customer) and 10 is life-changing (a death, a confession, a betrayal). Return exactly %d scores, in order.\n\n", a.Char.Name, len(idx))
	for n, i := range idx {
		fmt.Fprintf(&b, "%d. %s\n", n+1, batch[i].Text)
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
		return nil, fmt.Errorf("rate %s: %w", a.Char.Name, err)
	}
	var out struct {
		Scores []int `json:"scores"`
	}
	if err := resp.Decode(&out); err != nil {
		return nil, fmt.Errorf("rate %s: bad JSON: %w", a.Char.Name, err)
	}
	if len(out.Scores) != len(idx) {
		return nil, fmt.Errorf("%w: %s got %d for %d memories", ErrRatingMismatch, a.Char.Name, len(out.Scores), len(idx))
	}
	return out.Scores, nil
}

var rateSchema = &llm.Schema{Name: "rate_importance", Schema: llm.Object(map[string]any{
	"scores": llm.Array("one integer from 1 to 10 per memory, in order", llm.Int("importance")),
})}
