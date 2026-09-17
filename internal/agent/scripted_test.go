package agent

import (
	"context"
	"testing"

	"github.com/amirradjou/smalltown/internal/clock"
)

func TestScriptedPlanCoversTheDayAtRealPlaces(t *testing.T) {
	tn := loadTown(t)
	f := NewScripted(tn, 5)
	a := newAgent(t, tn, "Tomas Berg", f)
	if _, err := a.PlanDay(context.Background(), clock.At(1, 4, 30)); err != nil {
		t.Fatal(err)
	}
	if len(a.Plan) != 6 || a.Plan[0].Location != "tomas_home" || a.Plan[1].Location != "bakery" {
		t.Fatalf("plan = %+v", a.Plan)
	}
	if a.Plan[len(a.Plan)-1].End != a.Char.SleepMinute() {
		t.Fatalf("plan does not end at bedtime: %+v", a.Plan)
	}
}

func TestScriptedDecideAndFlush(t *testing.T) {
	tn := loadTown(t)
	f := NewScripted(tn, 5)
	a := newAgent(t, tn, "Eli Marsh", f)
	a.Location = "store"
	d, err := a.Decide(context.Background(), clock.At(1, 9, 0), Perception{Present: []string{"June Castellanos"}})
	if err != nil {
		t.Fatal(err)
	}
	if d.Action == "talk" && d.Target != "June Castellanos" {
		t.Fatalf("decision = %+v", d)
	}
	a.Observe(clock.At(1, 9, 0), "Tomas told me he still wants his money back.")
	if _, err := a.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	ms := a.Memory.All()
	last := ms[len(ms)-1]
	if last.Importance < 5 {
		t.Fatalf("money talk should rate high: %d", last.Importance)
	}
}

func TestKeywordImportance(t *testing.T) {
	if keywordImportance("I saw June at the park.") != 2 {
		t.Fatal("mundane sighting")
	}
	if got := keywordImportance("I talked with Tomas. Me: \"About the debt.\""); got != 8 {
		t.Fatalf("conversation about debt = %d", got)
	}
}
