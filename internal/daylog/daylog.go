// Package daylog renders an event log as a readable, day-by-day text story.
package daylog

import (
	"fmt"
	"io"

	"github.com/amirradjou/smalltown/internal/event"
)

// Write renders events grouped by day to w. Consecutive lines of one
// conversation are indented under the first so exchanges read as dialogue.
func Write(w io.Writer, events []event.Event) error {
	day := 0
	inTalk := false
	var last event.Event // previous line, to tell one conversation from the next
	for _, e := range events {
		if e.Time.Day() != day {
			day = e.Time.Day()
			if _, err := fmt.Fprintf(w, "\n=== Day %d ===\n", day); err != nil {
				return err
			}
			inTalk = false
		}
		line := e.String()
		if e.Kind == event.KindSay {
			if inTalk && sameTalk(last, e) {
				line = "    " + line
			}
			inTalk = true
		} else {
			inTalk = false
		}
		last = e
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}

// sameTalk reports whether two said lines belong to one conversation: same
// tick, same place, same two people. Two conversations in one tick are
// otherwise logged back to back.
func sameTalk(a, b event.Event) bool {
	if a.Time != b.Time || a.Location != b.Location {
		return false
	}
	return (a.Actor == b.Actor && a.Target == b.Target) || (a.Actor == b.Target && a.Target == b.Actor)
}
