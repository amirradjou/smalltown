package agent

import (
	"context"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/llm"
	"github.com/amirradjou/smalltown/internal/llm/fake"
)

func TestConverseAlternatesAndEnds(t *testing.T) {
	tn := loadTown(t)
	f := fake.New(1)
	var systems []string
	f.Handlers["converse"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		systems = append(systems, req.System)
		n := strings.Count(req.Messages[0].Text, "\n") - 1 // header line
		if strings.Contains(req.Messages[0].Text, OpeningMarker) {
			n = 0
		}
		return map[string]any{"say": "line " + string(rune('0'+n)), "end": n == 3}, nil
	}
	mira := newAgent(t, tn, "Mira Okafor", f)
	tomas := newAgent(t, tn, "Tomas Berg", f)
	mira.Location, tomas.Location = "bakery", "bakery"
	now := clock.At(1, 6, 40)

	lines, err := Converse(context.Background(), now, mira, tomas, 8)
	if err != nil {
		t.Fatal(err)
	}
	want := []Line{
		{"Mira Okafor", "line 0"},
		{"Tomas Berg", "line 1"},
		{"Mira Okafor", "line 2"},
		{"Tomas Berg", "line 3"},
	}
	if len(lines) != len(want) {
		t.Fatalf("lines = %+v", lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("line %d = %+v, want %+v", i, lines[i], want[i])
		}
	}
	if !strings.Contains(systems[0], "Say your opening line, as Mira Okafor speaking to Tomas Berg") || !strings.Contains(systems[1], "You are Tomas Berg") || !strings.Contains(systems[2], "You are Mira Okafor") {
		t.Fatalf("speakers not alternating from the opener: %q", systems)
	}
	if !strings.HasPrefix(mira.pending[0].Text, "I talked with Tomas Berg at Berg's bakery. Me: \"line 0\" Tomas Berg: \"line 1\"") {
		t.Fatalf("mira memory = %q", mira.pending[0].Text)
	}
	if !strings.HasPrefix(tomas.pending[0].Text, "I talked with Mira Okafor at Berg's bakery. Mira Okafor: \"line 0\" Me: \"line 1\"") {
		t.Fatalf("tomas memory = %q", tomas.pending[0].Text)
	}
	if mira.CanTalkTo("Tomas Berg", now.Add(10)) || tomas.CanTalkTo("Mira Okafor", now.Add(10)) {
		t.Fatal("cooldown not started")
	}
}

func TestConverseRespectsMaxLines(t *testing.T) {
	tn := loadTown(t)
	f := fake.New(1)
	lastFlags := 0
	f.Handlers["converse"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		if strings.Contains(req.System, "must be your last line") {
			lastFlags++
		}
		return map[string]any{"say": "and so on", "end": false}, nil
	}
	a, b := newAgent(t, tn, "Eli Marsh", f), newAgent(t, tn, "June Castellanos", f)
	lines, err := Converse(context.Background(), clock.At(1, 10, 0), a, b, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 4 || lastFlags != 1 {
		t.Fatalf("lines=%d lastFlags=%d", len(lines), lastFlags)
	}
}

func TestConverseIgnoresAnEarlyEnd(t *testing.T) {
	tn := loadTown(t)
	f := fake.New(1)
	var systems []string
	f.Handlers["converse"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		systems = append(systems, req.System)
		return map[string]any{"say": "Well, that's that.", "end": true}, nil
	}
	a, b := newAgent(t, tn, "Eli Marsh", f), newAgent(t, tn, "June Castellanos", f)
	lines, err := Converse(context.Background(), clock.At(1, 10, 0), a, b, 6)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != MinLines {
		t.Fatalf("lines = %d, want %d: an end before MinLines is ignored, the first one after it is honoured", len(lines), MinLines)
	}
	if !strings.Contains(systems[1], "as June Castellanos speaking to Eli Marsh") || !strings.Contains(systems[1], "Keep the conversation going") {
		t.Fatalf("first reply prompt = %q", systems[1])
	}
	if strings.Contains(systems[len(systems)-1], "Keep the conversation going") {
		t.Fatal("the reply that reaches MinLines may close the conversation")
	}
}

func TestConverseStripsASpeakerLabel(t *testing.T) {
	tn := loadTown(t)
	f := fake.New(1)
	replies := []string{"How are you, Mira?", "Tomas Berg: Busy as ever, June.", "June: Glad to hear it.", "Note: the oven is fixed."}
	f.Handlers["converse"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		say := replies[0]
		replies = replies[1:]
		return map[string]any{"say": say, "end": false}, nil
	}
	a, b := newAgent(t, tn, "June Castellanos", f), newAgent(t, tn, "Mira Okafor", f)
	lines, err := Converse(context.Background(), clock.At(1, 15, 0), a, b, 4)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{lines[1].Text, lines[2].Text, lines[3].Text}
	want := []string{"Busy as ever, June.", "Glad to hear it.", "Note: the oven is fixed."}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d = %q, want %q", i+1, got[i], want[i])
		}
	}
}

func TestConverseWithNothingToSayIsNoConversation(t *testing.T) {
	tn := loadTown(t)
	f := fake.New(1)
	f.Handlers["converse"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		return map[string]any{"say": "  ", "end": false}, nil
	}
	a, b := newAgent(t, tn, "Eli Marsh", f), newAgent(t, tn, "June Castellanos", f)
	now := clock.At(1, 10, 0)
	lines, err := Converse(context.Background(), now, a, b, 6)
	if err != nil || len(lines) != 0 {
		t.Fatalf("lines=%v err=%v", lines, err)
	}
	if len(a.pending) != 0 || !a.CanTalkTo("June Castellanos", now) {
		t.Fatal("an empty opener should leave no memory and no cooldown")
	}
}
