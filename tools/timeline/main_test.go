package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amirradjou/smalltown/internal/agent"
	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/embed"
	"github.com/amirradjou/smalltown/internal/event"
	"github.com/amirradjou/smalltown/internal/sim"
	"github.com/amirradjou/smalltown/internal/town"
)

func TestDrawsARecordedDay(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join("..", "..", "towns", "default.yaml")
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "town.yaml"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	tn, err := town.Load(src)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	ev, _ := sim.ParseScheduled("1 12:00 @bridge A barge runs aground.")
	s := sim.New(tn, agent.NewScripted(tn, 3), embed.NewHash(0), event.New(f), sim.Config{Days: 1, Seed: 3, Events: []sim.Scheduled{ev}})
	if err := s.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.Close()

	var out bytes.Buffer
	if err := draw(&out, dir, 1, "scripted"); err != nil {
		t.Fatal(err)
	}
	svg := out.String()
	for _, want := range []string{"<svg", "Mira Okafor", "A barge runs aground.", "Digest for the day", "</svg>"} {
		if !strings.Contains(svg, want) {
			t.Fatalf("svg lacks %q", want)
		}
	}
	if err := draw(&out, dir, 2, ""); err == nil {
		t.Fatal("a day with no events should be an error")
	}
}

func TestOverheardPicksTheLongestConversation(t *testing.T) {
	say := func(min int, actor, target, text string) event.Event {
		return event.Event{Time: clock.At(1, 0, min), Kind: event.KindSay, Actor: actor, Target: target, Text: text}
	}
	world := []event.Event{{Time: clock.At(1, 12, 0), Kind: event.KindWorld, Text: "A barge runs aground."}}
	early := []event.Event{say(8*60, "Priya", "Mira", "Morning."), say(8*60, "Mira", "Priya", "Morning.")}
	short := []event.Event{say(12*60, "June", "Mira", "Hello."), say(12*60, "Mira", "June", "Hi.")}
	long := []event.Event{say(18*60, "June", "Eli", "How are you?"), say(18*60, "Eli", "June", "Fine."), say(18*60, "June", "Eli", "Good."), say(18*60, "Eli", "June", "Bye.")}
	cat := func(parts ...[]event.Event) []event.Event {
		var out []event.Event
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}

	if got := overheardLines(cat(early, short, long), world); len(got) != 4 || !strings.Contains(got[0], "How are you?") {
		t.Fatalf("got %q, want the four-line conversation", got)
	}
	if got := overheardLines(cat(early, short), world); len(got) != 2 || !strings.Contains(got[0], "Hello.") {
		t.Fatalf("got %q, want the tie broken by the world event", got)
	}
	if got := overheardLines(early, nil); len(got) != 2 || !strings.Contains(got[0], "Morning.") {
		t.Fatalf("got %q, want the only conversation", got)
	}
	// Two conversations in the same tick and place stay apart.
	other := []event.Event{say(12*60, "Eli", "Tomas", "Got a minute?"), say(12*60, "Tomas", "Eli", "Sure."), say(12*60, "Eli", "Tomas", "Good.")}
	if got := overheardLines(cat(short, other), world); len(got) != 3 || !strings.Contains(got[0], "Got a minute?") {
		t.Fatalf("got %q, want only the three-line conversation", got)
	}
}
