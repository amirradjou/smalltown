package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amirradjou/smalltown/internal/agent"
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
