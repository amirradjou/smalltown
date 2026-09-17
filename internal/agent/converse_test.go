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
		return map[string]any{"say": "line " + string(rune('0'+n)), "end": n == 3}, nil
	}
	mira := newAgent(t, tn, "Mira Okafor", f)
	tomas := newAgent(t, tn, "Tomas Berg", f)
	mira.Location, tomas.Location = "bakery", "bakery"
	now := clock.At(1, 6, 40)

	lines, err := Converse(context.Background(), now, mira, tomas, "Morning, Tomas.", 8)
	if err != nil {
		t.Fatal(err)
	}
	want := []Line{
		{"Mira Okafor", "Morning, Tomas."},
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
	if !strings.Contains(systems[0], "You are Tomas Berg") || !strings.Contains(systems[1], "You are Mira Okafor") {
		t.Fatalf("speakers not alternating: %q", systems)
	}
	if !strings.HasPrefix(mira.pending[0].Text, "I talked with Tomas Berg at Berg's bakery. Me: \"Morning, Tomas.\" Tomas Berg: \"line 1\"") {
		t.Fatalf("mira memory = %q", mira.pending[0].Text)
	}
	if !strings.HasPrefix(tomas.pending[0].Text, "I talked with Mira Okafor at Berg's bakery. Mira Okafor: \"Morning, Tomas.\" Me: \"line 1\"") {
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
	lines, err := Converse(context.Background(), clock.At(1, 10, 0), a, b, "Mrs Castellanos!", 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 4 || lastFlags != 1 {
		t.Fatalf("lines=%d lastFlags=%d", len(lines), lastFlags)
	}
}
