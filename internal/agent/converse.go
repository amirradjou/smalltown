package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/llm"
)

// Line is one utterance in a conversation.
type Line struct {
	Speaker string
	Text    string
}

// Converse runs a conversation that a opens with b at their shared location.
// Each turn is one model call for the speaker with their own memories in
// context; the exchange ends when a speaker closes it or maxLines is reached.
// Both participants remember the whole transcript and start their cooldown.
func Converse(ctx context.Context, now clock.Time, a, b *Agent, opener string, maxLines int) ([]Line, error) {
	if maxLines < 2 {
		maxLines = 2
	}
	lines := []Line{{Speaker: a.Name(), Text: opener}}
	speaker, other := b, a
	for len(lines) < maxLines {
		say, end, err := speaker.reply(ctx, now, other.Name(), lines, len(lines) == maxLines-1)
		if err != nil {
			return lines, err
		}
		if say == "" {
			break
		}
		lines = append(lines, Line{Speaker: speaker.Name(), Text: say})
		if end {
			break
		}
		speaker, other = other, speaker
	}
	for _, p := range []*Agent{a, b} {
		p.Observe(now, transcript(p, a, b, lines))
	}
	a.MarkTalked(b.Name(), now)
	b.MarkTalked(a.Name(), now)
	return lines, nil
}

// reply produces the speaker's next line. When last is true the speaker is
// told the conversation must wrap up.
func (a *Agent) reply(ctx context.Context, now clock.Time, other string, lines []Line, last bool) (string, bool, error) {
	query := other + " " + lines[len(lines)-1].Text
	mems, err := a.Memory.Retrieve(ctx, query, now, 6)
	if err != nil {
		return "", false, err
	}
	var b strings.Builder
	b.WriteString(a.situation(now))
	fmt.Fprintf(&b, "You are in a conversation with %s.\n", other)
	b.WriteString(memoriesSection("Memories that come to mind", mems))
	b.WriteString("\nReply with your next line only, in your own voice, one to three sentences. ")
	if last {
		b.WriteString("This must be your last line: wrap the conversation up naturally.")
	} else {
		b.WriteString("Set end to true if this line naturally closes the conversation.")
	}
	b.WriteString("\n")

	var t strings.Builder
	for _, l := range lines {
		fmt.Fprintf(&t, "%s: %s\n", l.Speaker, l.Text)
	}
	req := llm.Request{
		Prefix:    a.Prefix,
		System:    b.String(),
		Messages:  []llm.Message{{Role: "user", Text: "Conversation so far:\n" + t.String()}},
		Output:    converseSchema,
		MaxTokens: 300,
		Tier:      llm.Smart,
	}
	resp, err := a.Client.Complete(ctx, req)
	if err != nil {
		return "", false, fmt.Errorf("converse %s: %w", a.Char.Name, err)
	}
	var out struct {
		Say string `json:"say"`
		End bool   `json:"end"`
	}
	if err := resp.Decode(&out); err != nil {
		return "", false, fmt.Errorf("converse %s: bad JSON: %w", a.Char.Name, err)
	}
	return strings.TrimSpace(out.Say), out.End || last, nil
}

var converseSchema = &llm.Schema{Name: "converse", Schema: llm.Object(map[string]any{
	"say": llm.String("the next line of dialogue, spoken words only"),
	"end": llm.Bool("true if this line ends the conversation"),
})}

// transcript renders a conversation as a first-person memory for p.
func transcript(p, a, b *Agent, lines []Line) string {
	other := b
	if p == b {
		other = a
	}
	var t strings.Builder
	fmt.Fprintf(&t, "I talked with %s at %s.", other.Name(), p.LocationName(p.Location))
	for _, l := range lines {
		who := l.Speaker
		if who == p.Name() {
			who = "Me"
		}
		fmt.Fprintf(&t, " %s: %q", who, l.Text)
	}
	return t.String()
}
