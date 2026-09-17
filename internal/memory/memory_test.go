package memory

import (
	"context"
	"testing"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/embed"
)

func newStream(t *testing.T) *Stream {
	t.Helper()
	return NewStream("Mira Okafor", embed.NewHash(0))
}

func add(t *testing.T, s *Stream, at clock.Time, text string, importance int) *Memory {
	t.Helper()
	m, err := s.Add(context.Background(), Memory{Time: at, Kind: KindObservation, Text: text, Importance: importance})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAddAssignsIDsAndClamps(t *testing.T) {
	s := newStream(t)
	a := add(t, s, clock.At(1, 7, 0), "Opened the café.", 0)
	b := add(t, s, clock.At(1, 7, 5), "Tomas delivered bread.", 42)
	if a.ID != 1 || b.ID != 2 || s.Len() != 2 {
		t.Fatalf("ids = %d,%d len=%d", a.ID, b.ID, s.Len())
	}
	if a.Importance != 1 || b.Importance != 10 {
		t.Fatalf("importance not clamped: %d %d", a.Importance, b.Importance)
	}
	if a.Owner != "Mira Okafor" || a.LastAccess != a.Time {
		t.Fatalf("defaults not filled: %+v", a)
	}
}

func TestRetrievePrefersRelevantThenImportantThenRecent(t *testing.T) {
	s := newStream(t)
	old := add(t, s, clock.At(1, 7, 0), "Tomas delivered the bread and complained about the price.", 4)
	add(t, s, clock.At(1, 8, 0), "Wiped the tables and refilled the sugar.", 1)
	big := add(t, s, clock.At(1, 8, 30), "Eli confessed he still owes Tomas money.", 9)
	add(t, s, clock.At(1, 9, 0), "June ordered her usual tea.", 2)

	now := clock.At(1, 10, 0)
	got, err := s.Retrieve(context.Background(), "complaints about the bread price", now, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != old {
		t.Fatalf("relevance should win: got %v", texts(got))
	}
	if got[1] != big {
		t.Fatalf("importance should be second: got %v", texts(got))
	}
	if old.LastAccess != now {
		t.Fatalf("LastAccess not bumped: %v", old.LastAccess)
	}

	// With no relevant text, a very old but important memory still surfaces.
	got, _ = s.Retrieve(context.Background(), "the weather", clock.At(3, 10, 0), 1)
	if got[0] != big {
		t.Fatalf("importance should win when nothing is relevant: %v", texts(got))
	}
}

func TestRecentAndSince(t *testing.T) {
	s := newStream(t)
	for h := 6; h < 12; h++ {
		add(t, s, clock.At(1, h, 0), "tick", 1)
	}
	if got := s.Recent(2); len(got) != 2 || got[0].ID != 5 {
		t.Fatalf("Recent = %v", ids(got))
	}
	if got := s.Recent(100); len(got) != 6 {
		t.Fatalf("Recent(100) = %v", ids(got))
	}
	if got := s.Since(clock.At(1, 10, 0)); len(got) != 2 || got[0].ID != 5 {
		t.Fatalf("Since = %v", ids(got))
	}
	if got, _ := s.Retrieve(context.Background(), "x", clock.At(1, 12, 0), 0); got != nil {
		t.Fatalf("Retrieve(k=0) = %v", got)
	}
}

func texts(ms []*Memory) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Text
	}
	return out
}

func ids(ms []*Memory) []int {
	out := make([]int, len(ms))
	for i, m := range ms {
		out[i] = m.ID
	}
	return out
}
