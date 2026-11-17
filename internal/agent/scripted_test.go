package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"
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

func TestScriptedDigestCountsTheDay(t *testing.T) {
	tn := loadTown(t)
	log := strings.Join([]string{
		`09:00 @cafe Mira Okafor → Eli Marsh: "Morning, Eli."`,
		`09:00 @cafe Eli Marsh → Mira Okafor: "Morning."`,
		`12:00 @bridge [world] A barge runs aground.`,
		`15:00 @cafe Eli Marsh → Mira Okafor: "Again?"`,
	}, "\n")
	got := scriptedDigest(tn, log)
	for _, want := range []string{"A barge runs aground", "2 conversations", "Eli Marsh and Mira Okafor talked 2 times"} {
		if !strings.Contains(got, want) {
			t.Fatalf("digest %q lacks %q", got, want)
		}
	}
	if !strings.Contains(got, "were not seen talking") {
		t.Fatalf("digest %q should name the quiet ones", got)
	}
	if got := scriptedDigest(tn, ""); !strings.Contains(got, "Nobody stopped to talk") {
		t.Fatalf("empty day: %q", got)
	}
}

func TestSampleLinesKeepsWorldEventsAndOrder(t *testing.T) {
	var lines []string
	for i := 0; i < 200; i++ {
		lines = append(lines, fmt.Sprintf("line %03d", i))
	}
	lines[150] = "line 150 [world] It rains."
	got := sampleLines(lines, 10)
	if len(got) != 10 {
		t.Fatalf("len = %d", len(got))
	}
	if !slices.Contains(got, lines[150]) {
		t.Fatal("world event dropped")
	}
	if !slices.IsSorted(got) {
		t.Fatalf("order lost: %v", got)
	}
	if short := sampleLines(lines[:5], 10); len(short) != 5 {
		t.Fatal("short input should pass through")
	}
}
