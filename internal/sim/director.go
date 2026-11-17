package sim

import (
	"fmt"
	"strings"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/event"
)

// Scheduled is a director event: something that happens to the town at a
// given time. Location may be empty, in which case everyone perceives it.
type Scheduled struct {
	At       clock.Time
	Location string
	Text     string
}

// ParseScheduled parses "<day> <HH:MM> [@location] <text>", e.g.
// "1 09:00 @bakery The oven breaks down with a bang."
func ParseScheduled(s string) (Scheduled, error) {
	fields := strings.Fields(s)
	if len(fields) < 3 {
		return Scheduled{}, fmt.Errorf("event %q: want \"<day> <HH:MM> [@location] <text>\"", s)
	}
	var day int
	if _, err := fmt.Sscanf(fields[0], "%d", &day); err != nil || day < 1 {
		return Scheduled{}, fmt.Errorf("event %q: bad day %q", s, fields[0])
	}
	minute, err := clock.ParseClock(fields[1])
	if err != nil {
		return Scheduled{}, fmt.Errorf("event %q: %w", s, err)
	}
	rest := fields[2:]
	ev := Scheduled{At: clock.At(day, 0, 0).Add(minute)}
	if strings.HasPrefix(rest[0], "@") {
		ev.Location = strings.TrimPrefix(rest[0], "@")
		rest = rest[1:]
	}
	ev.Text = strings.Join(rest, " ")
	if ev.Text == "" {
		return Scheduled{}, fmt.Errorf("event %q: missing text", s)
	}
	return ev, nil
}

// Inject makes a world event happen now. It is logged immediately and
// perceived by every awake character at the location (everyone if empty)
// on their next turn.
func (s *Sim) Inject(location, text string) error {
	if location != "" {
		if _, ok := s.Town.Location(location); !ok {
			return fmt.Errorf("inject: unknown location %q", location)
		}
	}
	return s.emit(event.Event{Time: s.Now, Kind: event.KindWorld, Location: location, Text: text})
}

// fireScheduled injects every scheduled event that is due at or before now.
func (s *Sim) fireScheduled(now clock.Time) error {
	for len(s.cfg.Events) > 0 && s.cfg.Events[0].At <= now {
		ev := s.cfg.Events[0]
		s.cfg.Events = s.cfg.Events[1:]
		if err := s.Inject(ev.Location, ev.Text); err != nil {
			return err
		}
	}
	return nil
}
