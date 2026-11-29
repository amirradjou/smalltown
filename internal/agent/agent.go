// Package agent is one character's mind: their state in the world, their
// memory stream, and the prompts and schemas behind planning, deciding and
// talking. The sim package drives agents; this package never touches the
// clock or the event log itself.
package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/embed"
	"github.com/amirradjou/smalltown/internal/llm"
	"github.com/amirradjou/smalltown/internal/memory"
	"github.com/amirradjou/smalltown/internal/town"
)

// Agent is a character in the running simulation.
type Agent struct {
	Char   town.Character
	Town   *town.Town
	Memory *memory.Stream
	Client llm.Client
	Prefix string // shared system-prompt prefix, identical for every agent

	Location string // current location id
	Activity string // what the agent is doing right now
	Plan     []PlanBlock

	// A detour is an activity chosen in place of the plan, until a time.
	detour      string
	detourUntil clock.Time

	// pending holds observations made this tick; they are rated for
	// importance in one batch and then written to memory.
	pending []memory.Memory
	// seen is the set of other characters present at the last perception,
	// used to skip a model call when nothing has changed.
	seen map[string]bool
	// lastTalk records when this agent last spoke with each other character.
	lastTalk map[string]clock.Time
	// news is every world event heard of, in order.
	news []heard
}

// New creates an agent at home, asleep, with an empty memory.
func New(c town.Character, t *town.Town, client llm.Client, e embed.Embedder, prefix string) *Agent {
	return &Agent{
		Char:     c,
		Town:     t,
		Memory:   memory.NewStream(c.Name, e),
		Client:   client,
		Prefix:   prefix,
		Location: c.Home,
		Activity: "sleeping",
		seen:     map[string]bool{},
		lastTalk: map[string]clock.Time{},
	}
}

// SetDetour replaces the planned activity with activity until the given time.
func (a *Agent) SetDetour(activity string, until clock.Time) {
	a.detour, a.detourUntil = activity, until
}

// IntendedActivity returns what the agent should be doing now: a detour if
// one is active, otherwise the current plan block's activity.
func (a *Agent) IntendedActivity(now clock.Time) (activity, location string) {
	blk, ok := a.CurrentBlock(now)
	if !ok {
		blk = PlanBlock{Activity: "has some free time", Location: a.Char.Home}
	}
	if a.detour != "" && now < a.detourUntil {
		return a.detour, a.Location
	}
	a.detour = ""
	return blk.Activity, blk.Location
}

// Name returns the character's name.
func (a *Agent) Name() string { return a.Char.Name }

// Awake reports whether the character is up at the given time of day.
func (a *Agent) Awake(t clock.Time) bool {
	m := t.MinuteOfDay()
	return m >= a.Char.WakeMinute() && m < a.Char.SleepMinute()
}

// LocationName returns the display name of a location id.
func (a *Agent) LocationName(id string) string {
	if l, ok := a.Town.Location(id); ok {
		return l.Name
	}
	return id
}

// Observe queues an observation to be rated and remembered at the end of the
// tick. Text should be written in the first person from the agent's view.
func (a *Agent) Observe(t clock.Time, text string) {
	a.pending = append(a.pending, memory.Memory{Time: t, Kind: memory.KindObservation, Text: text})
}

// Remember writes a memory immediately with a known importance.
func (a *Agent) Remember(ctx context.Context, m memory.Memory) error {
	_, err := a.Memory.Add(ctx, m)
	return err
}

// Prefix builds the shared system-prompt prefix: the town's lore, its
// locations and every character sheet. It is the same string for every call
// of a run so backends with prompt caching pay for it once.
func Prefix(t *town.Town) string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are simulating residents of %s, a small town.\n\n", t.Name)
	b.WriteString("## The town\n")
	b.WriteString(strings.TrimSpace(t.Lore))
	b.WriteString("\n\n## Places\n")
	for _, l := range t.Locations {
		fmt.Fprintf(&b, "- %s (id: %s): %s\n", l.Name, l.ID, l.Description)
	}
	b.WriteString("\n## Residents\n")
	for _, c := range t.Characters {
		b.WriteString(characterSheet(t, c))
		b.WriteString("\n")
	}
	b.WriteString(`## Rules of the simulation
- Each resident is played one at a time. Stay in character: their age, history, mood and grudges.
- Residents only know what they have seen, been told or remembered. They do not know other residents' private thoughts or the narration above about others' secrets.
- Speech is short and natural, the way people actually talk in a small town. No monologues.
- Answer only with the requested JSON.
`)
	return b.String()
}

func characterSheet(t *town.Town, c town.Character) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### %s, %d, %s\n", c.Name, c.Age, c.Occupation)
	fmt.Fprintf(&b, "Lives at %s", locName(t, c.Home))
	if c.Work != "" {
		fmt.Fprintf(&b, "; spends the day at %s", locName(t, c.Work))
	}
	fmt.Fprintf(&b, ". Up at %s, in bed by %s.\n", c.Wake, c.Sleep)
	if len(c.Traits) > 0 {
		fmt.Fprintf(&b, "Traits: %s.\n", strings.Join(c.Traits, ", "))
	}
	b.WriteString(strings.TrimSpace(c.Bio))
	b.WriteString("\n")
	if len(c.Relationships) > 0 {
		b.WriteString("Relationships:\n")
		for _, other := range t.CharacterNames() {
			if rel, ok := c.Relationships[other]; ok {
				fmt.Fprintf(&b, "- %s: %s\n", other, rel)
			}
		}
	}
	return b.String()
}

func locName(t *town.Town, id string) string {
	if l, ok := t.Location(id); ok {
		return l.Name
	}
	return id
}

// situation describes the agent's current moment for the per-call system
// prompt: who they are, when and where they are, what they are doing.
func (a *Agent) situation(now clock.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are %s.\n", a.Char.Name)
	fmt.Fprintf(&b, "It is %s. You are at %s", now, a.LocationName(a.Location))
	if a.Activity != "" {
		fmt.Fprintf(&b, ", %s", a.Activity)
	}
	b.WriteString(".\n")
	if blk, ok := a.CurrentBlock(now); ok {
		fmt.Fprintf(&b, "Your plan for now: %s at %s until %s.\n", blk.Activity, a.LocationName(blk.Location), clockOf(blk.End))
	}
	return b.String()
}

// memoriesSection formats retrieved memories for a prompt.
func memoriesSection(title string, ms []*memory.Memory) string {
	if len(ms) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n## %s\n", title)
	for _, m := range ms {
		fmt.Fprintf(&b, "- [%s] %s\n", m.Time, m.Text)
	}
	return b.String()
}

func clockOf(minuteOfDay int) string {
	return clock.Time(minuteOfDay).Clock()
}
