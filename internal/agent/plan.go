package agent

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/llm"
	"github.com/amirradjou/smalltown/internal/memory"
)

// PlanBlock is one entry of a daily plan. Start and End are minutes since
// midnight; Location is a location id.
type PlanBlock struct {
	Start    int
	End      int
	Activity string
	Location string
}

// CurrentBlock returns the plan block covering the given time.
func (a *Agent) CurrentBlock(t clock.Time) (PlanBlock, bool) {
	m := t.MinuteOfDay()
	for _, b := range a.Plan {
		if m >= b.Start && m < b.End {
			return b, true
		}
	}
	return PlanBlock{}, false
}

// PlanDay asks the model for today's plan and stores it, both on the agent
// and as a plan memory. The returned text is a one-line summary for the log.
func (a *Agent) PlanDay(ctx context.Context, now clock.Time) (string, error) {
	recent := a.Memory.Recent(12)
	system := a.situation(now) + fmt.Sprintf(`
Plan %s's day %d from waking (%s) to bed (%s) as 4 to 8 blocks. Blocks are in order, each ends when the next starts, and none overlap.
Routine days are fine; let the character's job, habits, worries and relationships shape the day. Use location ids from the list of places.
Example block: {"start": "07:00", "end": "12:00", "activity": "opens the café and serves the breakfast regulars", "location": "cafe"}`,
		a.Char.Name, now.Day(), a.Char.Wake, a.Char.Sleep) + memoriesSection("Recent memories", recent)

	req := llm.Request{
		Prefix:    a.Prefix,
		System:    system,
		Messages:  []llm.Message{{Role: "user", Text: "Write the plan."}},
		Output:    planSchema(a.Town.LocationIDs(), slots(a.Char.WakeMinute(), a.Char.SleepMinute())),
		MaxTokens: 1024,
		Tier:      llm.Cheap,
	}
	resp, err := a.Client.Complete(ctx, req)
	if err != nil {
		return "", fmt.Errorf("plan %s: %w", a.Char.Name, err)
	}
	var out struct {
		Blocks []struct {
			Start, End, Activity, Location string
		} `json:"blocks"`
	}
	if err := resp.Decode(&out); err != nil {
		return "", fmt.Errorf("plan %s: bad JSON: %w", a.Char.Name, err)
	}
	var blocks []PlanBlock
	for _, b := range out.Blocks {
		start, err1 := clock.ParseClock(b.Start)
		end, err2 := clock.ParseClock(b.End)
		if err1 != nil || err2 != nil {
			continue
		}
		if _, ok := a.Town.Location(b.Location); !ok {
			b.Location = a.Char.Home
		}
		blocks = append(blocks, PlanBlock{Start: start, End: end, Activity: strings.TrimSpace(b.Activity), Location: b.Location})
	}
	a.Plan = normalisePlan(blocks, a.Char.WakeMinute(), a.Char.SleepMinute(), a.Char.Home)

	summary := a.planSummary()
	err = a.Remember(ctx, memory.Memory{
		Time:       now,
		Kind:       memory.KindPlan,
		Text:       fmt.Sprintf("My plan for day %d: %s", now.Day(), summary),
		Importance: 3,
	})
	return summary, err
}

// slots lists the half-hour clock times from wake to sleep inclusive; plans
// are made of those so the model cannot invent unparsable times.
func slots(wake, sleep int) []string {
	var out []string
	for m := wake - wake%30; m <= sleep; m += 30 {
		out = append(out, clockOf(m))
	}
	return out
}

func planSchema(locations, times []string) *llm.Schema {
	return &llm.Schema{Name: "plan_day", Schema: llm.Object(map[string]any{
		"blocks": llm.Array("the day's blocks in order", llm.Object(map[string]any{
			"start":    llm.Enum("start time", times),
			"end":      llm.Enum("end time, later than start", times),
			"activity": llm.String("what the character does, a short phrase in the present tense, e.g. 'opens the café and serves the breakfast regulars'"),
			"location": llm.Enum("where, a location id", locations),
		})),
	})}
}

// normalisePlan sorts blocks by start, repairs an end that is not after its
// start by using the next block's start, drops empty or overlapping ones,
// clips them to the waking day and fills gaps so every waking minute is
// covered.
func normalisePlan(blocks []PlanBlock, wake, sleep int, home string) []PlanBlock {
	sort.SliceStable(blocks, func(i, j int) bool { return blocks[i].Start < blocks[j].Start })
	for i := range blocks {
		if blocks[i].End > blocks[i].Start {
			continue
		}
		if i+1 < len(blocks) {
			blocks[i].End = blocks[i+1].Start
		} else {
			blocks[i].End = sleep
		}
	}
	var out []PlanBlock
	cursor := wake
	for _, b := range blocks {
		if b.Activity == "" || b.End <= b.Start {
			continue
		}
		if b.Start < cursor {
			b.Start = cursor
		}
		if b.End > sleep {
			b.End = sleep
		}
		if b.End <= b.Start {
			continue
		}
		if b.Start > cursor {
			out = append(out, PlanBlock{Start: cursor, End: b.Start, Activity: "has some free time", Location: home})
		}
		out = append(out, b)
		cursor = b.End
	}
	if cursor < sleep {
		out = append(out, PlanBlock{Start: cursor, End: sleep, Activity: "has some free time", Location: home})
	}
	return out
}

func (a *Agent) planSummary() string {
	parts := make([]string, 0, len(a.Plan))
	for _, b := range a.Plan {
		parts = append(parts, fmt.Sprintf("%s %s (%s)", clockOf(b.Start), b.Activity, a.LocationName(b.Location)))
	}
	return strings.Join(parts, "; ")
}
