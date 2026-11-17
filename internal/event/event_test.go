package event

import (
	"bytes"
	"testing"

	"github.com/amirradjou/smalltown/internal/clock"
)

func TestAppendAssignsSeqAndWritesSink(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf)
	e1, _ := l.Append(Event{Time: clock.At(1, 7, 0), Kind: KindMove, Actor: "Mira", Location: "cafe", Text: "walks to the cafe"})
	e2, _ := l.Append(Event{Time: clock.At(1, 7, 30), Kind: KindSay, Actor: "Mira", Target: "Tomas", Location: "cafe", Text: "Morning!"})
	if e1.Seq != 1 || e2.Seq != 2 {
		t.Fatalf("seq = %d, %d", e1.Seq, e2.Seq)
	}
	if l.Len() != 2 {
		t.Fatalf("Len = %d", l.Len())
	}

	got, err := Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].Target != "Tomas" || got[1].Time != clock.At(1, 7, 30) {
		t.Fatalf("round trip = %+v", got)
	}
}

func TestSinceAndBetween(t *testing.T) {
	l := New(nil)
	for h := 6; h < 12; h++ {
		if _, err := l.Append(Event{Time: clock.At(1, h, 0), Kind: KindDo, Actor: "A", Text: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := l.Since(4); len(got) != 2 || got[0].Seq != 5 {
		t.Fatalf("Since(4) = %+v", got)
	}
	if got := l.Since(6); got != nil {
		t.Fatalf("Since(len) = %+v, want nil", got)
	}
	got := l.Between(clock.At(1, 8, 0), clock.At(1, 10, 0))
	if len(got) != 2 || got[0].Time.Hour() != 8 || got[1].Time.Hour() != 9 {
		t.Fatalf("Between = %+v", got)
	}
}

func TestString(t *testing.T) {
	e := Event{Time: clock.At(1, 9, 5), Kind: KindSay, Actor: "Mira", Target: "Tomas", Location: "bakery", Text: "Hi"}
	if got := e.String(); got != `09:05 @bakery Mira → Tomas: "Hi"` {
		t.Fatalf("String = %q", got)
	}
	w := Event{Time: clock.At(1, 9, 5), Kind: KindWorld, Text: "It starts to rain."}
	if got := w.String(); got != "09:05 [world] It starts to rain." {
		t.Fatalf("String = %q", got)
	}
}
