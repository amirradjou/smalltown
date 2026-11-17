package daylog

import (
	"bytes"
	"testing"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/event"
)

func TestWriteGroupsByDayAndIndentsDialogue(t *testing.T) {
	events := []event.Event{
		{Time: clock.At(1, 6, 30), Kind: event.KindPlan, Actor: "Mira Okafor", Location: "mira_home", Text: "plans the day: 07:00 opens (the Kettle café)"},
		{Time: clock.At(1, 7, 0), Kind: event.KindSay, Actor: "Mira Okafor", Target: "Tomas Berg", Location: "bakery", Text: "Morning."},
		{Time: clock.At(1, 7, 0), Kind: event.KindSay, Actor: "Tomas Berg", Target: "Mira Okafor", Location: "bakery", Text: "Bread's late."},
		{Time: clock.At(1, 7, 0), Kind: event.KindSay, Actor: "Eli Marsh", Target: "June Castellanos", Location: "store", Text: "Rain later."},
		{Time: clock.At(1, 7, 0), Kind: event.KindSay, Actor: "June Castellanos", Target: "Eli Marsh", Location: "store", Text: "Good."},
		{Time: clock.At(2, 5, 30), Kind: event.KindMove, Actor: "June Castellanos", Location: "park", Text: "goes to the riverside park"},
	}
	var buf bytes.Buffer
	if err := Write(&buf, events); err != nil {
		t.Fatal(err)
	}
	want := `
=== Day 1 ===
06:30 @mira_home Mira Okafor plans the day: 07:00 opens (the Kettle café)
07:00 @bakery Mira Okafor → Tomas Berg: "Morning."
    07:00 @bakery Tomas Berg → Mira Okafor: "Bread's late."
07:00 @store Eli Marsh → June Castellanos: "Rain later."
    07:00 @store June Castellanos → Eli Marsh: "Good."

=== Day 2 ===
05:30 @park June Castellanos goes to the riverside park
`
	if buf.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", buf.String(), want)
	}
}
