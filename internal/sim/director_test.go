package sim

import (
	"context"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/embed"
	"github.com/amirradjou/smalltown/internal/event"
	"github.com/amirradjou/smalltown/internal/llm"
)

func TestParseScheduled(t *testing.T) {
	ev, err := ParseScheduled("2 09:30 @bakery The oven breaks down.")
	if err != nil {
		t.Fatal(err)
	}
	if ev.At != clock.At(2, 9, 30) || ev.Location != "bakery" || ev.Text != "The oven breaks down." {
		t.Fatalf("ev = %+v", ev)
	}
	ev, err = ParseScheduled("1 07:00 It rains all day.")
	if err != nil || ev.Location != "" || ev.Text != "It rains all day." {
		t.Fatalf("ev = %+v err = %v", ev, err)
	}
	for _, bad := range []string{"", "1 09:00", "x 09:00 text", "1 9pm text", "1 09:00 @park"} {
		if _, err := ParseScheduled(bad); err == nil {
			t.Errorf("%q: expected an error", bad)
		}
	}
}

func TestScheduledEventIsPerceived(t *testing.T) {
	tn := loadTown(t)
	f := scripted(1)
	var perceived []string
	f.Handlers["decide"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		if strings.Contains(req.System, "The oven breaks down.") {
			perceived = append(perceived, req.System[len("You are "):strings.Index(req.System, ".")])
		}
		return map[string]any{"action": "continue", "activity": "", "thought": "Hm."}, nil
	}
	log := event.New(nil)
	s := New(tn, f, embed.NewHash(0), log, Config{
		Days: 1, Seed: 1, TickMinutes: 30,
		Events: []Scheduled{
			{At: clock.At(1, 11, 0), Text: "The oven breaks down."}, // out of order on purpose
			{At: clock.At(1, 8, 0), Location: "park", Text: "A heron lands on the bandstand."},
		},
	})
	if err := s.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	var world []event.Event
	for _, e := range log.All() {
		if e.Kind == event.KindWorld {
			world = append(world, e)
		}
	}
	if len(world) != 2 || world[0].Time != clock.At(1, 8, 0) || world[1].Time != clock.At(1, 11, 0) {
		t.Fatalf("world events = %+v", world)
	}
	// Everyone awake at 11:00 notices the town-wide event exactly once.
	if len(perceived) != 5 {
		t.Fatalf("perceived by %v", perceived)
	}
}

func TestInjectRejectsUnknownLocation(t *testing.T) {
	s := New(loadTown(t), scripted(1), embed.NewHash(0), event.New(nil), Config{})
	if err := s.Inject("moon", "x"); err == nil {
		t.Fatal("expected an error")
	}
}
