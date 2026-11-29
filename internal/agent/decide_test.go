package agent

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/llm"
	"github.com/amirradjou/smalltown/internal/llm/fake"
)

func TestPerceiveReportsNoveltyOnce(t *testing.T) {
	a := newAgent(t, loadTown(t), "Mira Okafor", fake.New(1))
	a.Location = "cafe"
	now := clock.At(1, 8, 0)
	if !a.Perceive(now, Perception{Present: []string{"Priya Nair"}}) {
		t.Fatal("first sighting should be novel")
	}
	if a.Perceive(now.Add(30), Perception{Present: []string{"Priya Nair"}}) {
		t.Fatal("same company, nothing new: should not be novel")
	}
	if !a.Perceive(now.Add(60), Perception{Present: []string{"Priya Nair"}, Events: []string{"Priya Nair ordered soup."}}) {
		t.Fatal("an event should be novel")
	}
	a.ForgetPresence()
	if !a.Perceive(now.Add(90), Perception{Present: []string{"Priya Nair"}}) {
		t.Fatal("after moving, presence is novel again")
	}
	if len(a.pending) != 3 || !strings.Contains(a.pending[0].Text, "I saw Priya Nair at the Kettle café") {
		t.Fatalf("pending = %+v", a.pending)
	}
}

func TestDecideTalkNeedsEligibleTarget(t *testing.T) {
	tn := loadTown(t)
	f := fake.New(1)
	var gotSchema map[string]any
	f.Handlers["decide"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		gotSchema = req.Output.Schema
		return map[string]any{"action": "talk", "target": "Tomas Berg", "to_say": "Morning, Tomas.", "activity": "", "thought": "He looks tired."}, nil
	}
	a := newAgent(t, tn, "Mira Okafor", f)
	a.Location = "bakery"
	now := clock.At(1, 6, 45)
	p := Perception{Present: []string{"Tomas Berg"}}

	d, err := a.Decide(context.Background(), now, p)
	if err != nil {
		t.Fatal(err)
	}
	if d.Action != "talk" || d.Target != "Tomas Berg" || d.Opener != "Morning, Tomas." {
		t.Fatalf("decision = %+v", d)
	}
	if _, ok := gotSchema["properties"].(map[string]any)["target"]; !ok {
		t.Fatal("schema should offer a target when someone is here")
	}
	if len(a.pending) != 1 || a.pending[0].Text != "I thought: He looks tired." {
		t.Fatalf("thought not observed: %+v", a.pending)
	}

	// Within the cooldown the same target is not eligible, so the schema
	// has no talk option and the model's "talk" degrades to continue.
	a.MarkTalked("Tomas Berg", now)
	d, err = a.Decide(context.Background(), now.Add(60), p)
	if err != nil {
		t.Fatal(err)
	}
	if d.Action != "continue" {
		t.Fatalf("decision during cooldown = %+v", d)
	}
	if _, ok := gotSchema["properties"].(map[string]any)["target"]; ok {
		t.Fatal("schema should not offer a target during cooldown")
	}
	if !a.CanTalkTo("Tomas Berg", now.Add(TalkCooldown)) {
		t.Fatal("cooldown should have expired")
	}
}

func TestDecideGuardsBadModelOutput(t *testing.T) {
	f := fake.New(1)
	f.Handlers["decide"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		return map[string]any{"action": "do", "activity": "   ", "thought": ""}, nil
	}
	a := newAgent(t, loadTown(t), "Eli Marsh", f)
	d, err := a.Decide(context.Background(), clock.At(1, 9, 0), Perception{Events: []string{"It started raining."}})
	if err != nil {
		t.Fatal(err)
	}
	if d.Action != "continue" {
		t.Fatalf("do without activity should degrade: %+v", d)
	}
}

func TestDecideWithSchemaOnlyFake(t *testing.T) {
	a := newAgent(t, loadTown(t), "Eli Marsh", fake.New(4))
	a.Location = "store"
	d, err := a.Decide(context.Background(), clock.At(1, 9, 0), Perception{Present: []string{"June Castellanos"}})
	if err != nil {
		t.Fatal(err)
	}
	if d.Action != "continue" && d.Action != "do" && d.Action != "talk" {
		t.Fatalf("action = %q", d.Action)
	}
}

// Local models fill JSON fields in the order the schema lists them, and the
// schema is marshalled with sorted keys: the listener and the thought must
// come before the words, or the words get addressed to someone else.
func TestDecideSchemaPicksTheListenerBeforeTheWords(t *testing.T) {
	b, err := json.Marshal(decideSchema([]string{"Tomas Berg"}).Schema["properties"])
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	target, thought, say := strings.Index(s, `"target"`), strings.Index(s, `"thought"`), strings.Index(s, `"to_say"`)
	if target < 0 || thought < 0 || say < 0 || !(target < say && thought < say) {
		t.Fatalf("field order in %s", s)
	}
}
