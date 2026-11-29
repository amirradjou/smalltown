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

func TestNewsIsRememberedAsImportantWithoutRating(t *testing.T) {
	f := fake.New(1)
	var rated []string
	f.Handlers["rate_importance"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		rated = append(rated, req.System)
		return map[string]any{"scores": []int{2}}, nil
	}
	a := newAgent(t, loadTown(t), "Mira Okafor", f)
	a.Location = "cafe"
	noon := clock.At(1, 12, 0)
	if !a.Perceive(noon.Add(30), Perception{News: []News{{Time: noon, Text: "The barge crew come in soaked."}}}) {
		t.Fatal("news is novel")
	}
	a.Observe(noon.Add(30), "I thought: what a day.")
	if _, err := a.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(rated) != 1 || strings.Contains(rated[0], "barge") || !strings.Contains(rated[0], "Return exactly 1 scores") {
		t.Fatalf("rating prompts = %q", rated)
	}
	ms := a.Memory.All()
	if len(ms) != 2 || ms[0].Text != "Earlier today, at 12:00: The barge crew come in soaked." || ms[0].Importance != NewsImportance || ms[1].Importance != 2 {
		t.Fatalf("memories = %+v", ms)
	}
	// Only news: no rating call at all.
	a.Perceive(noon.Add(60), Perception{News: []News{{Time: noon.Add(60), Text: "The bells ring."}}})
	if _, err := a.Flush(context.Background()); err != nil || len(rated) != 1 {
		t.Fatalf("err=%v ratings=%d", err, len(rated))
	}
}

func TestNewsReachesDecideAndConversePrompts(t *testing.T) {
	f := fake.New(1)
	var decideSys, converseSys []string
	f.Handlers["decide"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		decideSys = append(decideSys, req.System)
		return map[string]any{"action": "continue", "activity": "", "thought": "Hm."}, nil
	}
	f.Handlers["converse"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		converseSys = append(converseSys, req.System)
		return map[string]any{"say": "Did you see them?", "end": true}, nil
	}
	tn := loadTown(t)
	mira, june := newAgent(t, tn, "Mira Okafor", f), newAgent(t, tn, "June Castellanos", f)
	mira.Location, june.Location = "cafe", "cafe"
	noon := clock.At(1, 12, 0)
	barge := News{Time: noon, Text: "The barge crew come in soaked."}

	p := Perception{News: []News{barge}}
	mira.Perceive(noon, p)
	if _, err := mira.Decide(context.Background(), noon, p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(decideSys[0], "- The barge crew come in soaked.") || strings.Contains(decideSys[0], "News you have heard") {
		t.Fatalf("on the spot the news is noticed, not listed twice: %s", decideSys[0])
	}

	later := noon.Add(180)
	p = Perception{Present: []string{"June Castellanos"}}
	mira.Perceive(later, p)
	if _, err := mira.Decide(context.Background(), later, p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(decideSys[1], "## News you have heard\n- Earlier today, at 12:00: The barge crew come in soaked.") {
		t.Fatalf("three hours later: %s", decideSys[1])
	}
	if _, err := Converse(context.Background(), later, mira, june, 4); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(converseSys[0], "News you have heard") || strings.Contains(converseSys[1], "News you have heard") {
		t.Fatal("Mira's opener carries her news; June has heard none")
	}
	if strings.Contains(mira.newsSection(clock.At(2, 12, 0), true), "barge") {
		t.Fatal("news older than a day is no longer listed")
	}
}
