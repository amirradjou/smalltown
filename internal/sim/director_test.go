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
		// Noticed on the spot, not recalled later under "News you have heard".
		if strings.Contains(req.System, "\n- The oven breaks down.\n") {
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

func TestWorldEventsLingerAtTheirPlace(t *testing.T) {
	s := New(loadTown(t), scripted(1), embed.NewHash(0), event.New(nil), Config{})
	mira, eli, june, tomas := s.byName["Mira Okafor"], s.byName["Eli Marsh"], s.byName["June Castellanos"], s.byName["Tomas Berg"]
	mira.Location, eli.Location, june.Location, tomas.Location = "bridge", "cafe", "park", "bakery"

	noon := clock.At(1, 12, 0)
	s.Now = noon
	if err := s.Inject("bridge", "A barge runs aground."); err != nil {
		t.Fatal(err)
	}
	if err := s.Inject("", "Church bells ring."); err != nil {
		t.Fatal(err)
	}
	news := func(a string, at clock.Time) []string {
		var out []string
		for _, n := range s.perception(s.byName[a], at).News {
			out = append(out, n.As(at))
		}
		return out
	}

	if got := news("Mira Okafor", noon); len(got) != 2 || got[0] != "A barge runs aground." || got[1] != "Church bells ring." {
		t.Fatalf("on the spot: %q", got)
	}
	if got := news("Mira Okafor", noon.Add(30)); len(got) != 0 {
		t.Fatalf("heard twice: %q", got)
	}
	if got := news("Eli Marsh", noon); len(got) != 1 || got[0] != "Church bells ring." {
		t.Fatalf("elsewhere: %q", got)
	}
	eli.Location = "bridge"
	if got := news("Eli Marsh", noon.Add(30)); len(got) != 1 || got[0] != "Earlier today, at 12:00: A barge runs aground." {
		t.Fatalf("late arrival: %q", got)
	}
	june.Location = "bridge"
	if got := news("June Castellanos", noon.Add(EventLinger)); len(got) != 1 || got[0] != "Earlier today, at 12:00: Church bells ring." {
		t.Fatalf("after the barge has faded: %q", got)
	}
	if got := news("Tomas Berg", clock.At(2, 7, 0)); len(got) != 1 || got[0] != "On day 1 at 12:00: Church bells ring." {
		t.Fatalf("next morning: %q", got)
	}
}
