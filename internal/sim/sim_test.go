package sim

import (
	"bytes"
	"context"
	"errors"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amirradjou/smalltown/internal/agent"
	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/embed"
	"github.com/amirradjou/smalltown/internal/event"
	"github.com/amirradjou/smalltown/internal/llm"
	"github.com/amirradjou/smalltown/internal/llm/fake"
	"github.com/amirradjou/smalltown/internal/llm/record"
	"github.com/amirradjou/smalltown/internal/town"
)

func loadTown(t *testing.T) *town.Town {
	t.Helper()
	tn, err := town.Load(filepath.Join("..", "..", "towns", "default.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return tn
}

// scripted returns a fake whose plans send everyone to the café mid-morning
// and whose decisions always try to talk, so a day produces conversations.
func scripted(seed uint64) *fake.Client {
	f := fake.New(seed)
	f.Handlers["plan_day"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		return map[string]any{"blocks": []map[string]any{
			{"start": "06:00", "end": "10:00", "activity": "does the morning chores", "location": "park"},
			{"start": "10:00", "end": "12:00", "activity": "has coffee", "location": "cafe"},
			{"start": "12:00", "end": "23:00", "activity": "works", "location": "store"},
		}}, nil
	}
	f.Handlers["decide"] = func(req llm.Request, rng *rand.Rand) (any, error) {
		props := req.Output.Schema["properties"].(map[string]any)
		if tgt, ok := props["target"]; ok {
			names := tgt.(map[string]any)["enum"].([]string)
			return map[string]any{"action": "talk", "target": names[0], "opener": "Hello there.", "activity": "", "thought": "Company."}, nil
		}
		return map[string]any{"action": "continue", "activity": "", "thought": "Quiet."}, nil
	}
	f.Handlers["converse"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		return map[string]any{"say": "Yes, quite.", "end": strings.Count(req.Messages[0].Text, "\n") > 3}, nil
	}
	return f
}

func TestOneDayProducesPlansMovesAndTalk(t *testing.T) {
	tn := loadTown(t)
	log := event.New(nil)
	var warnings []error
	days := 0
	s := New(tn, scripted(1), embed.NewHash(0), log, Config{
		Days: 1, Seed: 1,
		Warn:     func(err error) { warnings = append(warnings, err) },
		OnDayEnd: func(int) { days++ },
	})
	if err := s.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if days != 1 || s.Now != clock.At(2, 0, 0) {
		t.Fatalf("days=%d now=%v", days, s.Now)
	}
	counts := map[event.Kind]int{}
	for _, e := range log.All() {
		counts[e.Kind]++
	}
	if counts[event.KindPlan] != 5 {
		t.Fatalf("every character should plan once: %v", counts)
	}
	if counts[event.KindMove] < 10 || counts[event.KindSay] < 4 {
		t.Fatalf("expected movement and conversation: %v", counts)
	}
	for _, a := range s.Agents {
		if a.Memory.Len() < 3 {
			t.Errorf("%s has only %d memories", a.Name(), a.Memory.Len())
		}
		if a.Pending() != 0 {
			t.Errorf("%s has unflushed observations", a.Name())
		}
	}
	for _, w := range warnings {
		if !errors.Is(w, agent.ErrRatingMismatch) {
			t.Errorf("unexpected warning: %v", w)
		}
	}
}

func TestRunIsDeterministicAndReplays(t *testing.T) {
	tn := loadTown(t)
	run := func(client llm.Client) []event.Event {
		log := event.New(nil)
		s := New(tn, client, embed.NewHash(0), log, Config{Days: 1, Seed: 7, TickMinutes: 60})
		if err := s.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		return log.All()
	}
	var rec bytes.Buffer
	first := run(record.NewRecorder(fake.New(7), &rec))
	second := run(fake.New(7))
	if len(first) != len(second) {
		t.Fatalf("event counts differ: %d vs %d", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("event %d differs:\n%v\n%v", i, first[i], second[i])
		}
	}
	rp, err := record.NewReplayer(bytes.NewReader(rec.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	replayed := run(rp)
	if len(replayed) != len(first) || rp.Remaining() != 0 {
		t.Fatalf("replay: %d events (want %d), %d calls left over", len(replayed), len(first), rp.Remaining())
	}
	for i := range first {
		if replayed[i] != first[i] {
			t.Fatalf("replayed event %d differs:\n%v\n%v", i, first[i], replayed[i])
		}
	}
}

func TestNothingNewMeansNoCall(t *testing.T) {
	tn := loadTown(t)
	f := scripted(3)
	decides := 0
	f.Handlers["decide"] = func(req llm.Request, rng *rand.Rand) (any, error) {
		decides++
		return map[string]any{"action": "continue", "activity": "", "thought": "Quiet."}, nil
	}
	s := New(tn, f, embed.NewHash(0), event.New(nil), Config{Days: 1, Seed: 3, TickMinutes: 15})
	if err := s.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	// 96 ticks × 5 agents; only arrivals and events trigger a decision.
	if decides == 0 || decides > 60 {
		t.Fatalf("decide calls = %d", decides)
	}
}

func TestEveryDayEndsWithADigest(t *testing.T) {
	tn := loadTown(t)
	log := event.New(nil)
	s := New(tn, agent.NewScripted(tn, 3), embed.NewHash(0), log, Config{Days: 2, Seed: 3})
	if err := s.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	var digests []event.Event
	for _, e := range log.All() {
		if e.Kind == event.KindDigest {
			digests = append(digests, e)
		}
	}
	if len(digests) != 2 {
		t.Fatalf("digests = %d, want one per day", len(digests))
	}
	for i, d := range digests {
		if d.Time.Day() != i+1 || d.Text == "" {
			t.Fatalf("digest %d = %+v", i, d)
		}
	}
	if all := log.All(); all[len(all)-1].Kind != event.KindDigest {
		t.Fatal("the digest should be the day's last event")
	}
}
