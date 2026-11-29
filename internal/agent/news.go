package agent

import (
	"fmt"
	"strings"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/memory"
)

// News is a world event (a director event) as a character hears of it.
type News struct {
	Time clock.Time // when it happened
	Text string
}

// NewsImportance is the importance a heard world event is remembered with.
// Director events are notable by design; left to a small model they were
// rated below the character's own passing thoughts and never recalled.
const NewsImportance = 8

// newsShown is how many recent news items go into decide and reply prompts.
const newsShown = 3

// As reads the news at time now: as it happens, or as something that
// happened earlier, so a late arrival knows it is not happening right now.
func (n News) As(now clock.Time) string {
	switch {
	case n.Time == now:
		return n.Text
	case n.Time.Day() == now.Day():
		return fmt.Sprintf("Earlier today, at %s: %s", n.Time.Clock(), n.Text)
	default:
		return fmt.Sprintf("On day %d at %s: %s", n.Time.Day(), n.Time.Clock(), n.Text)
	}
}

// heard is a news item and when the character heard it.
type heard struct {
	News
	at clock.Time
}

// hear remembers news with NewsImportance (it is not sent for rating) and
// keeps it for the "News you have heard" prompt section.
func (a *Agent) hear(now clock.Time, n News) {
	a.pending = append(a.pending, memory.Memory{Time: now, Kind: memory.KindObservation, Text: n.As(now), Importance: NewsImportance})
	a.news = append(a.news, heard{News: n, at: now})
}

// newsSection lists the most recent news heard before now (news heard this
// very tick is already in front of the character) from the last day.
func (a *Agent) newsSection(now clock.Time, includeNow bool) string {
	var items []string
	for i := len(a.news) - 1; i >= 0 && len(items) < newsShown; i-- {
		h := a.news[i]
		if (!includeNow && h.at >= now) || now-h.Time >= clock.MinutesPerDay {
			continue
		}
		items = append(items, "- "+h.As(now))
	}
	if len(items) == 0 {
		return ""
	}
	return "\n## News you have heard\n" + strings.Join(items, "\n") + "\n"
}
