package agent

import (
	"context"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/embed"
	"github.com/amirradjou/smalltown/internal/llm"
	"github.com/amirradjou/smalltown/internal/llm/fake"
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

func newAgent(t *testing.T, tn *town.Town, name string, client llm.Client) *Agent {
	t.Helper()
	c, ok := tn.Character(name)
	if !ok {
		t.Fatalf("no character %q", name)
	}
	return New(c, tn, client, embed.NewHash(0), Prefix(tn))
}

func TestPrefixContainsEveryoneAndIsStable(t *testing.T) {
	tn := loadTown(t)
	p := Prefix(tn)
	for _, c := range tn.Characters {
		if !strings.Contains(p, "### "+c.Name) {
			t.Errorf("prefix lacks %s", c.Name)
		}
	}
	if !strings.Contains(p, "(id: cafe)") {
		t.Error("prefix lacks location ids")
	}
	if p != Prefix(tn) {
		t.Error("prefix not deterministic")
	}
}

func TestAwake(t *testing.T) {
	a := newAgent(t, loadTown(t), "Tomas Berg", fake.New(1))
	if a.Awake(clock.At(1, 4, 0)) || !a.Awake(clock.At(1, 4, 30)) || a.Awake(clock.At(1, 21, 0)) {
		t.Fatal("wake/sleep window wrong")
	}
}

func TestPlanDayWithRealisticFake(t *testing.T) {
	tn := loadTown(t)
	f := fake.New(1)
	f.Handlers["plan_day"] = func(req llm.Request, _ *rand.Rand) (any, error) {
		if !strings.Contains(req.System, "You are Mira Okafor") {
			t.Errorf("system prompt lacks identity: %s", req.System)
		}
		return map[string]any{"blocks": []map[string]any{
			{"start": "09:00", "end": "14:00", "activity": "serves lunch", "location": "cafe"},
			{"start": "06:30", "end": "07:00", "activity": "gets bread from Tomas", "location": "bakery"},
			{"start": "13:30", "end": "15:00", "activity": "overlaps and gets clipped", "location": "park"},
			{"start": "nonsense", "end": "16:00", "activity": "dropped", "location": "park"},
			{"start": "16:00", "end": "15:00", "activity": "end repaired from next start", "location": "park"},
			{"start": "20:00", "end": "23:30", "activity": "closes up and reads", "location": "mars"},
		}}, nil
	}
	a := newAgent(t, tn, "Mira Okafor", f)
	summary, err := a.PlanDay(context.Background(), clock.At(1, 6, 30))
	if err != nil {
		t.Fatal(err)
	}
	want := []PlanBlock{
		{6*60 + 30, 7 * 60, "gets bread from Tomas", "bakery"},
		{7 * 60, 9 * 60, "has some free time", "mira_home"},
		{9 * 60, 14 * 60, "serves lunch", "cafe"},
		{14 * 60, 15 * 60, "overlaps and gets clipped", "park"},
		{15 * 60, 16 * 60, "has some free time", "mira_home"},
		{16 * 60, 20 * 60, "end repaired from next start", "park"},
		{20 * 60, 23 * 60, "closes up and reads", "mira_home"},
	}
	if len(a.Plan) != len(want) {
		t.Fatalf("plan = %+v", a.Plan)
	}
	for i := range want {
		if a.Plan[i] != want[i] {
			t.Fatalf("block %d = %+v, want %+v", i, a.Plan[i], want[i])
		}
	}
	if blk, ok := a.CurrentBlock(clock.At(1, 10, 0)); !ok || blk.Activity != "serves lunch" {
		t.Fatalf("CurrentBlock = %+v %v", blk, ok)
	}
	if !strings.HasPrefix(summary, "06:30 gets bread from Tomas (Berg's bakery)") {
		t.Fatalf("summary = %q", summary)
	}
	if a.Memory.Len() != 1 || !strings.HasPrefix(a.Memory.All()[0].Text, "My plan for day 1") {
		t.Fatalf("plan memory = %+v", a.Memory.All())
	}
}

func TestSlots(t *testing.T) {
	got := slots(6*60+30, 8*60)
	want := []string{"06:30", "07:00", "07:30", "08:00"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("slots = %v", got)
	}
	if got := slots(4*60+45, 6*60); got[0] != "04:30" {
		t.Fatalf("odd wake time should round down: %v", got)
	}
}

func TestPlanDayWithSchemaOnlyFake(t *testing.T) {
	a := newAgent(t, loadTown(t), "June Castellanos", fake.New(9))
	if _, err := a.PlanDay(context.Background(), clock.At(1, 5, 30)); err != nil {
		t.Fatal(err)
	}
	if len(a.Plan) == 0 || a.Plan[0].Start != a.Char.WakeMinute() || a.Plan[len(a.Plan)-1].End != a.Char.SleepMinute() {
		t.Fatalf("plan does not cover the waking day: %+v", a.Plan)
	}
}
