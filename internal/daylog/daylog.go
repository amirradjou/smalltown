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
			if inTalk {
				line = "    " + line
			}
			inTalk = true
		} else {
			inTalk = false
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}
