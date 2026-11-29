package agent

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/llm"
)

// TalkCooldown is how long two characters wait before they can start another
// conversation with each other.
const TalkCooldown = 3 * 60

// Perception is what an agent can notice at its location this tick: who else
// is here and what others have done here since the agent last looked.
type Perception struct {
	Present []string // other characters at the same location
	Events  []string // recent happenings here, as seen by this agent
}

// Perceive records the perception and reports whether anything is new: a
// character who was not here last tick, or an event. When nothing is new the
// agent simply carries on and no model is called.
func (a *Agent) Perceive(now clock.Time, p Perception) bool {
	novel := len(p.Events) > 0
	seen := make(map[string]bool, len(p.Present))
	for _, name := range p.Present {
		seen[name] = true
		if !a.seen[name] {
			novel = true
			a.Observe(now, fmt.Sprintf("I saw %s at %s.", name, a.LocationName(a.Location)))
		}
	}
	for _, e := range p.Events {
		a.Observe(now, e)
	}
	a.seen = seen
	return novel
}

// ForgetPresence clears who the agent saw last, e.g. after moving.
func (a *Agent) ForgetPresence() { a.seen = map[string]bool{} }

// CanTalkTo reports whether the cooldown with other has passed.
func (a *Agent) CanTalkTo(other string, now clock.Time) bool {
	last, ok := a.lastTalk[other]
	return !ok || now-last >= TalkCooldown
}

// MarkTalked records a conversation with other at time now.
func (a *Agent) MarkTalked(other string, now clock.Time) { a.lastTalk[other] = now }

// Decision is what an agent chose to do after noticing something.
type Decision struct {
	Action   string `json:"action"`   // continue | do | talk
	Activity string `json:"activity"` // for do: what, staying at the current location
	Target   string `json:"target"`   // for talk: who
	// Opener is the first thing said, for talk. Its JSON key sorts after
	// "target" and "thought": schema properties are emitted in key order and
	// local models fill them in that order, so the listener is chosen before
	// the line is written.
	Opener  string `json:"to_say"`
	Thought string `json:"thought"` // one sentence of inner monologue
}

// Decide asks the model how the agent reacts to a perception.
func (a *Agent) Decide(ctx context.Context, now clock.Time, p Perception) (Decision, error) {
	var eligible []string
	for _, name := range p.Present {
		if a.CanTalkTo(name, now) {
			eligible = append(eligible, name)
		}
	}
	sort.Strings(eligible)

	query := strings.Join(append(append([]string{}, p.Present...), p.Events...), " ")
	mems, err := a.Memory.Retrieve(ctx, query, now, 8)
	if err != nil {
		return Decision{}, err
	}

	var b strings.Builder
	b.WriteString(a.situation(now))
	b.WriteString("\n## What you notice\n")
	if len(p.Present) > 0 {
		fmt.Fprintf(&b, "Also here: %s.\n", strings.Join(p.Present, ", "))
	} else {
		b.WriteString("Nobody else is here.\n")
	}
	for _, e := range p.Events {
		fmt.Fprintf(&b, "- %s\n", e)
	}
	b.WriteString(memoriesSection("Memories that come to mind", mems))
	b.WriteString(`
Decide what ` + a.Char.Name + ` does next: "continue" the plan, "do" something else for a while here`)
	if len(eligible) > 0 {
		b.WriteString(`, or "talk" to someone here. Talk only when there is a reason: something on your mind, a relationship, something you just noticed. Most of the time people just carry on`)
	}
	b.WriteString(". Give one sentence of inner thought either way.\n")

	req := llm.Request{
		Prefix:    a.Prefix,
		System:    b.String(),
		Messages:  []llm.Message{{Role: "user", Text: "Decide."}},
		Output:    decideSchema(eligible),
		MaxTokens: 400,
		Tier:      llm.Cheap,
	}
	resp, err := a.Client.Complete(ctx, req)
	if err != nil {
		return Decision{}, fmt.Errorf("decide %s: %w", a.Char.Name, err)
	}
	var d Decision
	if err := resp.Decode(&d); err != nil {
		return Decision{}, fmt.Errorf("decide %s: bad JSON: %w", a.Char.Name, err)
	}
	d.Activity = strings.TrimSpace(d.Activity)
	d.Opener = strings.TrimSpace(d.Opener)
	// Guard the model: talk needs an eligible target and an opener; do needs
	// an activity. Anything else degrades to continue.
	switch d.Action {
	case "talk":
		if !contains(eligible, d.Target) || d.Opener == "" {
			d.Action = "continue"
		}
	case "do":
		if d.Activity == "" {
			d.Action = "continue"
		}
	default:
		d.Action = "continue"
	}
	if d.Thought != "" {
		a.Observe(now, "I thought: "+strings.TrimSpace(d.Thought))
	}
	return d, nil
}

func decideSchema(eligible []string) *llm.Schema {
	actions := []string{"continue", "do"}
	props := map[string]any{
		"activity": llm.String("for do: what the character does instead, third person present tense like 'wipes down the counter'; empty otherwise"),
		"thought":  llm.String("one sentence of inner monologue, first person"),
	}
	if len(eligible) > 0 {
		actions = append(actions, "talk")
		props["target"] = llm.Enum("for talk: who to talk to", eligible)
		props["to_say"] = llm.String("for talk: the first thing said, spoken to the person chosen as target, in the character's voice; empty otherwise")
	}
	props["action"] = llm.Enum("what to do", actions)
	return &llm.Schema{Name: "decide", Schema: llm.Object(props)}
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
