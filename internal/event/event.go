// Package event is the append-only log of everything that happens in the town.
// It is the simulation's source of truth: renderers, digests and replays all
// read from it rather than from live state.
package event

import (
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"github.com/amirradjou/smalltown/internal/clock"
)

// Kind classifies an event.
type Kind string

const (
	KindPlan    Kind = "plan"    // a character made a plan for the day
	KindMove    Kind = "move"    // a character moved to a location
	KindDo      Kind = "do"      // a character performed an activity
	KindSay     Kind = "say"     // a character said something to another
	KindWorld   Kind = "world"   // a director-injected or scripted world event
	KindDigest  Kind = "digest"  // an end-of-day summary
	KindReflect Kind = "reflect" // a character formed a higher-level belief
)

// Event is one thing that happened. Actor/Target are character names, Location
// is a location name; all are empty when they don't apply.
type Event struct {
	Seq      int        `json:"seq"`
	Time     clock.Time `json:"time"`
	Kind     Kind       `json:"kind"`
	Actor    string     `json:"actor,omitempty"`
	Target   string     `json:"target,omitempty"`
	Location string     `json:"location,omitempty"`
	Text     string     `json:"text"`
}

// String renders the event as one human-readable line.
func (e Event) String() string {
	where := ""
	if e.Location != "" {
		where = " @" + e.Location
	}
	switch e.Kind {
	case KindSay:
		return fmt.Sprintf("%s%s %s → %s: %q", e.Time.Clock(), where, e.Actor, e.Target, e.Text)
	case KindWorld:
		return fmt.Sprintf("%s%s [world] %s", e.Time.Clock(), where, e.Text)
	case KindDigest:
		return fmt.Sprintf("%s [digest] %s", e.Time.Clock(), e.Text)
	default:
		return fmt.Sprintf("%s%s %s %s", e.Time.Clock(), where, e.Actor, e.Text)
	}
}

// Log is an in-memory, append-only event log. It is safe for concurrent use.
// An optional sink receives every event as a JSON line as it is appended.
type Log struct {
	mu     sync.Mutex
	events []Event
	sink   io.Writer
}

// New returns an empty log. If sink is non-nil every appended event is also
// written to it as one JSON line.
func New(sink io.Writer) *Log { return &Log{sink: sink} }

// Append assigns the next sequence number, stores the event and returns it.
func (l *Log) Append(e Event) (Event, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e.Seq = len(l.events) + 1
	l.events = append(l.events, e)
	if l.sink != nil {
		b, err := json.Marshal(e)
		if err != nil {
			return e, err
		}
		if _, err := l.sink.Write(append(b, '\n')); err != nil {
			return e, fmt.Errorf("event sink: %w", err)
		}
	}
	return e, nil
}

// Len returns the number of events logged so far.
func (l *Log) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.events)
}

// All returns a copy of every event in order.
func (l *Log) All() []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Event, len(l.events))
	copy(out, l.events)
	return out
}

// Since returns the events with a sequence number greater than seq.
func (l *Log) Since(seq int) []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	if seq >= len(l.events) {
		return nil
	}
	out := make([]Event, len(l.events)-seq)
	copy(out, l.events[seq:])
	return out
}

// Between returns the events with from <= Time < to, in order.
func (l *Log) Between(from, to clock.Time) []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Event
	for _, e := range l.events {
		if e.Time >= from && e.Time < to {
			out = append(out, e)
		}
	}
	return out
}

// Read parses a JSONL stream written by a Log sink back into events.
func Read(r io.Reader) ([]Event, error) {
	dec := json.NewDecoder(r)
	var out []Event
	for {
		var e Event
		if err := dec.Decode(&e); err == io.EOF {
			return out, nil
		} else if err != nil {
			return out, fmt.Errorf("event %d: %w", len(out)+1, err)
		}
		out = append(out, e)
	}
}
