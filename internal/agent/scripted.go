package agent

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"sort"
	"strings"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/llm"
	"github.com/amirradjou/smalltown/internal/llm/fake"
	"github.com/amirradjou/smalltown/internal/town"
)

// NewScripted returns a fake model that answers this package's schemas with
// rule-based behaviour: routine plans built from each character's home and
// work, occasional conversations from stock lines, and keyword importance.
// It is the no-model baseline — the "cheap planner" the README asks about —
// and it makes dry runs, demos and tests produce a town that actually moves.
func NewScripted(t *town.Town, seed uint64) *fake.Client {
	f := fake.New(seed)
	f.Handlers["plan_day"] = func(req llm.Request, rng *rand.Rand) (any, error) {
		c, ok := t.Character(whoIs(req))
		if !ok {
			return nil, fmt.Errorf("scripted: cannot tell who is planning")
		}
		return map[string]any{"blocks": scriptedPlan(t, c, rng)}, nil
	}
	f.Handlers["decide"] = func(req llm.Request, rng *rand.Rand) (any, error) {
		props := req.Output.Schema["properties"].(map[string]any)
		thought := thoughts[rng.IntN(len(thoughts))]
		if tgt, ok := props["target"]; ok && rng.Float64() < 0.5 {
			names := tgt.(map[string]any)["enum"].([]string)
			other := names[rng.IntN(len(names))]
			return map[string]any{"action": "talk", "target": other, "activity": "", "thought": thought}, nil
		}
		if rng.Float64() < 0.15 {
			return map[string]any{"action": "do", "activity": detours[rng.IntN(len(detours))], "thought": thought}, nil
		}
		return map[string]any{"action": "continue", "activity": "", "thought": thought}, nil
	}
	f.Handlers["converse"] = func(req llm.Request, rng *rand.Rand) (any, error) {
		if strings.Contains(req.Messages[0].Text, OpeningMarker) {
			if m := listenerRe.FindStringSubmatch(req.System); m != nil {
				return map[string]any{"say": opener(m[1], rng), "end": false}, nil
			}
		}
		n := strings.Count(req.Messages[0].Text, "\n") - 1
		return map[string]any{"say": replies[rng.IntN(len(replies))], "end": n >= 3 && rng.Float64() < 0.6}, nil
	}
	f.Handlers["rate_importance"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		var scores []int
		for _, line := range strings.Split(req.System, "\n") {
			if m := itemRe.FindStringSubmatch(line); m != nil {
				scores = append(scores, keywordImportance(m[1]))
			}
		}
		return map[string]any{"scores": scores}, nil
	}
	f.Handlers["digest"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		return map[string]any{"digest": scriptedDigest(t, req.Messages[0].Text)}, nil
	}
	return f
}

var (
	whoRe = regexp.MustCompile(`You are ([^.\n]+)\.`)
	// listenerRe finds who the speaker is addressing in a converse prompt.
	listenerRe = regexp.MustCompile(` speaking to ([^,]+), `)
	itemRe     = regexp.MustCompile(`^\d+\. (.*)$`)
	sayRe      = regexp.MustCompile(`^(\d\d:\d\d)(?: @\S+)? (.+?) → (.+?): "`)
	worldRe    = regexp.MustCompile(`\[world\] (.*)$`)
)

// scriptedDigest counts the day instead of reading it: how many
// conversations, the pair who talked most, any world events, and who kept to
// themselves.
func scriptedDigest(t *town.Town, log string) string {
	talks := map[string]int{} // "A and B" -> conversations
	seen := map[string]bool{} // time + pair, one per conversation
	spoke := map[string]bool{}
	var world []string
	for _, line := range strings.Split(log, "\n") {
		if m := sayRe.FindStringSubmatch(line); m != nil {
			a, b := m[2], m[3]
			if b < a {
				a, b = b, a
			}
			pair := a + " and " + b
			if !seen[m[1]+pair] {
				seen[m[1]+pair] = true
				talks[pair]++
			}
			spoke[a], spoke[b] = true, true
		} else if m := worldRe.FindStringSubmatch(line); m != nil {
			world = append(world, strings.TrimSuffix(m[1], "."))
		}
	}
	var parts []string
	if len(world) > 0 {
		parts = append(parts, "The talk of the day: "+strings.Join(world, "; ")+".")
	}
	n := len(seen)
	switch n {
	case 0:
		parts = append(parts, "Nobody stopped to talk; everyone kept to their routine.")
	default:
		pairs := make([]string, 0, len(talks))
		for pair := range talks {
			pairs = append(pairs, pair)
		}
		sort.Slice(pairs, func(i, j int) bool {
			if talks[pairs[i]] != talks[pairs[j]] {
				return talks[pairs[i]] > talks[pairs[j]]
			}
			return pairs[i] < pairs[j]
		})
		convs := "conversation"
		if n > 1 {
			convs = "conversations"
		}
		if most := talks[pairs[0]]; most > 1 {
			parts = append(parts, fmt.Sprintf("%d %s around town; %s talked %d times.", n, convs, pairs[0], most))
		} else {
			shown := strings.Join(pairs[:min(4, len(pairs))], "; ")
			if len(pairs) > 4 {
				shown += "; and others"
			}
			parts = append(parts, fmt.Sprintf("%d %s around town: %s.", n, convs, shown))
		}
	}
	var quiet []string
	for _, c := range t.Characters {
		if !spoke[c.Name] {
			quiet = append(quiet, c.Name)
		}
	}
	if len(quiet) > 0 && n > 0 {
		verb := " was"
		if len(quiet) > 1 {
			verb = " were"
		}
		parts = append(parts, joinNames(quiet)+verb+" not seen talking to anyone.")
	}
	return strings.Join(parts, " ")
}

func whoIs(req llm.Request) string {
	if m := whoRe.FindStringSubmatch(req.System); m != nil {
		return m[1]
	}
	return ""
}

// scriptedPlan is a routine day: get ready, work with a social stop around
// lunch, another stop in the late afternoon, then home.
func scriptedPlan(t *town.Town, c town.Character, rng *rand.Rand) []map[string]any {
	work := c.Work
	if work == "" {
		work = c.Home
	}
	social := []string{"cafe", "park", "store", "bridge", "bakery"}
	pick := func() string {
		for i := 0; i < 5; i++ {
			s := social[rng.IntN(len(social))]
			if _, ok := t.Location(s); ok && s != work {
				return s
			}
		}
		return c.Home
	}
	wake, sleep := c.WakeMinute(), c.SleepMinute()
	hhmm := func(m int) string { return clock.Time(m).Clock() }
	lunch := 12*60 + 30*rng.IntN(3)
	late := 16*60 + 30*rng.IntN(4)
	blocks := []map[string]any{
		{"start": hhmm(wake), "end": hhmm(wake + 30), "activity": "gets ready for the day", "location": c.Home},
		{"start": hhmm(wake + 30), "end": hhmm(lunch), "activity": "works through the morning", "location": work},
		{"start": hhmm(lunch), "end": hhmm(lunch + 60), "activity": "takes a break", "location": pick()},
		{"start": hhmm(lunch + 60), "end": hhmm(late), "activity": "works through the afternoon", "location": work},
		{"start": hhmm(late), "end": hhmm(late + 60), "activity": "runs an errand", "location": pick()},
		{"start": hhmm(late + 60), "end": hhmm(sleep), "activity": "spends the evening at home", "location": c.Home},
	}
	// Characters who are up before the town keep their early hours at work.
	if wake < 6*60 {
		blocks[1]["start"] = hhmm(wake + 30)
	}
	return blocks
}

var thoughts = []string{
	"Same as every day, more or less.",
	"I wonder what that's about.",
	"Better get on with it.",
	"Something's off today.",
	"I should say something. Or not.",
}

var detours = []string{
	"stops to look at the river",
	"tidies up for a while",
	"reads the notice board",
	"sits down for a minute",
}

var replies = []string{
	"Fine, fine. Busy morning.",
	"Did you hear about the bridge?",
	"I keep meaning to ask you something.",
	"Can't complain. Well, I could.",
	"Weather's turning, mark my words.",
	"Right. I'd best get back.",
	"Say hello to everyone for me.",
}

func opener(other string, rng *rand.Rand) string {
	first := strings.Fields(other)[0]
	options := []string{
		"Morning, " + first + ".",
		first + "! Haven't seen you in a while.",
		"Got a minute, " + first + "?",
	}
	return options[rng.IntN(len(options))]
}

var weighty = []string{"money", "owe", "debt", "sick", "dizzy", "closed", "fire", "secret", "leaving", "dead", "confess"}

func keywordImportance(text string) int {
	lower := strings.ToLower(text)
	score := 2
	if strings.HasPrefix(lower, "i talked with") {
		score += 3
	}
	if strings.HasPrefix(lower, "i thought") {
		score++
	}
	for _, w := range weighty {
		if strings.Contains(lower, w) {
			score += 3
			break
		}
	}
	return min(score, 10)
}

// joinNames writes "A", "A and B" or "A, B and C".
func joinNames(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
