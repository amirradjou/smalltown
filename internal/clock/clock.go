// Package clock is the simulation's notion of time: whole minutes counted from
// the start of day 1. Nothing in the simulation uses wall-clock time.
package clock

import "fmt"

// MinutesPerDay is the length of a simulated day.
const MinutesPerDay = 24 * 60

// Time is a point in simulated time, in minutes since 00:00 on day 1.
type Time int

// At builds a Time from a 1-based day and a time of day.
func At(day, hour, minute int) Time {
	return Time((day-1)*MinutesPerDay + hour*60 + minute)
}

// Day returns the 1-based day number.
func (t Time) Day() int { return int(t)/MinutesPerDay + 1 }

// Hour returns the hour of day, 0–23.
func (t Time) Hour() int { return (int(t) % MinutesPerDay) / 60 }

// Minute returns the minute of the hour, 0–59.
func (t Time) Minute() int { return int(t) % 60 }

// MinuteOfDay returns minutes since midnight, 0–1439.
func (t Time) MinuteOfDay() int { return int(t) % MinutesPerDay }

// Add advances the time by n minutes.
func (t Time) Add(n int) Time { return t + Time(n) }

// StartOfDay returns 00:00 of the same day.
func (t Time) StartOfDay() Time { return t - Time(t.MinuteOfDay()) }

// Clock returns the time of day as "HH:MM".
func (t Time) Clock() string { return fmt.Sprintf("%02d:%02d", t.Hour(), t.Minute()) }

// String returns e.g. "Day 2 07:30".
func (t Time) String() string { return fmt.Sprintf("Day %d %s", t.Day(), t.Clock()) }

// ParseClock parses "HH:MM" into minutes since midnight.
func ParseClock(s string) (int, error) {
	var h, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil {
		return 0, fmt.Errorf("clock %q: want HH:MM", s)
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, fmt.Errorf("clock %q: out of range", s)
	}
	return h*60 + m, nil
}
