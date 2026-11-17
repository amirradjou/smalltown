package clock

import "testing"

func TestTimeParts(t *testing.T) {
	tm := At(2, 7, 30)
	if tm.Day() != 2 || tm.Hour() != 7 || tm.Minute() != 30 {
		t.Fatalf("got day=%d hour=%d minute=%d", tm.Day(), tm.Hour(), tm.Minute())
	}
	if got := tm.String(); got != "Day 2 07:30" {
		t.Fatalf("String() = %q", got)
	}
	if got := tm.Add(30 * 60).String(); got != "Day 3 13:30" {
		t.Fatalf("Add across midnight = %q", got)
	}
	if got := tm.StartOfDay(); got != At(2, 0, 0) {
		t.Fatalf("StartOfDay = %v", got)
	}
}

func TestParseClock(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int
		ok   bool
	}{
		{"00:00", 0, true},
		{"07:05", 425, true},
		{"23:59", 1439, true},
		{"24:00", 0, false},
		{"7am", 0, false},
	} {
		got, err := ParseClock(tc.in)
		if (err == nil) != tc.ok {
			t.Errorf("ParseClock(%q) err=%v, want ok=%v", tc.in, err, tc.ok)
			continue
		}
		if tc.ok && got != tc.want {
			t.Errorf("ParseClock(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}
