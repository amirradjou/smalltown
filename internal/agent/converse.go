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

// MinLines is how long a conversation runs before a speaker may close it.
// Local models tend to close every conversation on the first reply, which
// leaves two-line exchanges, so an earlier end is ignored.
const MinLines = 4

// Converse runs a conversation that a opens with b at their shared location.
// Each turn, the opening line included, is one model call for the speaker
// with their own memories and news in context; the exchange ends when a
// speaker closes it (from MinLines on) or maxLines is reached. Both
// participants remember the whole transcript and start their cooldown. If a
// has nothing to say, there is no conversation and no lines are returned.
func Converse(ctx context.Context, now clock.Time, a, b *Agent, maxLines int) ([]Line, error) {
	if maxLines < 2 {
		maxLines = 2
	}
	var lines []Line
	speaker, other := a, b
	for len(lines) < maxLines {
		say, end, err := speaker.reply(ctx, now, other.Name(), lines, len(lines) == maxLines-1)
		if err != nil {
			return lines, err
		}
		say = speaker.stripSpeakerLabel(say)
		if say == "" {
			break
		}
		lines = append(lines, Line{Speaker: speaker.Name(), Text: say})
		if end && len(lines) >= min(MinLines, maxLines) {
			break
		}
		speaker, other = other, speaker
	}
	if len(lines) == 0 {
		return nil, nil
	}
	for _, p := range []*Agent{a, b} {
		p.Observe(now, transcript(p, a, b, lines))
	}
	a.MarkTalked(b.Name(), now)
	b.MarkTalked(a.Name(), now)
	return lines, nil
}

// reply produces the speaker's next line, or the opening line when lines is
// empty. When last is true the speaker is told the conversation must wrap up.
func (a *Agent) reply(ctx context.Context, now clock.Time, other string, lines []Line, last bool) (string, bool, error) {
	query := other
	if len(lines) > 0 {
		query += " " + lines[len(lines)-1].Text
	}
	mems, err := a.Memory.Retrieve(ctx, query, now, 6)
	if err != nil {
		return "", false, err
	}
	var b strings.Builder
	b.WriteString(a.situation(now))
	if len(lines) == 0 {
		fmt.Fprintf(&b, "You have decided to start a conversation with %s.\n", other)
	} else {
		fmt.Fprintf(&b, "You are talking with %s, and it is your turn to speak to them.\n", other)
	}
	b.WriteString(a.newsSection(now, true))
	b.WriteString(memoriesSection("Memories that come to mind", mems))
	if len(lines) == 0 {
		fmt.Fprintf(&b, "\nSay your opening line, as %s speaking to %s, one or two sentences in your own voice. ", a.Char.Name, other)
	} else {
		fmt.Fprintf(&b, "\nReply with your next line only, as %s speaking to %s, one to three sentences in your own voice. ", a.Char.Name, other)
	}
	b.WriteString("Write only the spoken words, with no name in front. Do not repeat anything already said. ")
	switch {
	case last:
		b.WriteString("This must be your last line: wrap the conversation up naturally.")
	case len(lines)+1 < MinLines:
		b.WriteString("Keep the conversation going: answer, ask something back or bring up what is on your mind. Set end to false.")
	default:
		b.WriteString("Set end to true only if this line naturally closes the conversation.")
	}
	b.WriteString("\n")

	var t strings.Builder
	for _, l := range lines {
		fmt.Fprintf(&t, "%s: %s\n", l.Speaker, l.Text)
	}
	if len(lines) == 0 {
		t.WriteString(OpeningMarker + "\n")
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

// stripSpeakerLabel removes a leading "Name:" that models copy from the
// transcript format, for any resident's full or first name.
func (a *Agent) stripSpeakerLabel(say string) string {
	head, rest, ok := strings.Cut(say, ":")
	if !ok {
		return say
	}
	head = strings.TrimSpace(head)
	for _, c := range a.Town.Characters {
		first, _, _ := strings.Cut(c.Name, " ")
		if head == c.Name || head == first {
			return strings.TrimSpace(rest)
		}
	}
	return say
}

// OpeningMarker stands in for the transcript before the first line; the
// scripted backend looks for it to answer with an opener.
const OpeningMarker = "(nothing yet: you speak first)"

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
