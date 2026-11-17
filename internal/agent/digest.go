package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/amirradjou/smalltown/internal/llm"
)

// MaxDigestLines caps how much of a day goes into the digest prompt, so a busy
// day still fits a small local model's context window.
const MaxDigestLines = 60

// Digest asks the model, as the town's narrator, for a short summary of one
// day. lines are that day's notable events, one per line, oldest first; when
// there are more than MaxDigestLines, an even sample is sent, always keeping
// world events. It is a smart-tier call: one per simulated day.
func Digest(ctx context.Context, client llm.Client, prefix string, day int, lines []string) (string, error) {
	lines = sampleLines(lines, MaxDigestLines)
	system := fmt.Sprintf(`You are the narrator of the town, not one of the residents. Below is what happened on day %d.
Write the day's digest: 2 to 4 plain sentences on what mattered — who spent time with whom, anything unusual, any tension or kindness. Use only what the log shows; do not invent events. No headings, no lists.`, day)
	req := llm.Request{
		Prefix:    prefix,
		System:    system,
		Messages:  []llm.Message{{Role: "user", Text: "Day log:\n" + strings.Join(lines, "\n")}},
		Output:    &llm.Schema{Name: "digest", Schema: llm.Object(map[string]any{"digest": llm.String("the day's digest, 2 to 4 sentences")})},
		MaxTokens: 400,
		Tier:      llm.Smart,
	}
	resp, err := client.Complete(ctx, req)
	if err != nil {
		return "", fmt.Errorf("digest day %d: %w", day, err)
	}
	var out struct {
		Digest string `json:"digest"`
	}
	if err := resp.Decode(&out); err != nil {
		return "", fmt.Errorf("digest day %d: bad JSON: %w", day, err)
	}
	text := strings.Join(strings.Fields(out.Digest), " ")
	if text == "" {
		return "", fmt.Errorf("digest day %d: empty", day)
	}
	return text, nil
}

// sampleLines keeps every "[world]" line and an evenly spaced sample of the
// rest, in the original order, so that at most max lines remain.
func sampleLines(lines []string, max int) []string {
	if len(lines) <= max {
		return lines
	}
	keep := make([]bool, len(lines))
	var rest []int
	budget := max
	for i, l := range lines {
		if strings.Contains(l, "[world]") && budget > 0 {
			keep[i] = true
			budget--
		} else {
			rest = append(rest, i)
		}
	}
	for k := 0; k < budget && len(rest) > 0; k++ {
		keep[rest[k*len(rest)/budget]] = true
	}
	out := make([]string, 0, max)
	for i, l := range lines {
		if keep[i] {
			out = append(out, l)
		}
	}
	return out
}
