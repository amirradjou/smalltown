// Package sim runs the town: it owns the clock, the agents and the event log
// and drives the perceive → decide → act loop tick by tick. Everything is
// sequential and seeded so a run is reproducible from its seed plus its
// recorded model calls.
package sim

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sort"

	"github.com/amirradjou/smalltown/internal/agent"
	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/embed"
	"github.com/amirradjou/smalltown/internal/event"
	"github.com/amirradjou/smalltown/internal/llm"
	"github.com/amirradjou/smalltown/internal/town"
)

// Config tunes a run.
type Config struct {
	Days        int
	TickMinutes int    // simulated minutes per tick (default 30)
	Seed        uint64 // orders agents within a tick
	MaxLines    int    // conversation line budget (default 6)
	// Events are director events, fired when the clock reaches them.
	Events []Scheduled
	// Warn receives non-fatal problems (e.g. a bad importance rating).
	Warn func(error)
	// OnEvent is called for every event as it is logged.
	OnEvent func(event.Event)
	// OnDayEnd is called after the last tick of each day.
	OnDayEnd func(day int)
}

// Sim is a running town.
type Sim struct {
	Town   *town.Town
	Agents []*agent.Agent
	Log    *event.Log
	Now    clock.Time

	cfg    Config
	client llm.Client
	rng    *rand.Rand
	byName map[string]*agent.Agent
	cursor map[string]int // per-agent: last event seq they have perceived
	awake  map[string]bool
	world  []event.Event           // world events so far, in order
	heard  map[string]map[int]bool // per-agent: world events (by seq) already perceived
}

// EventLinger is how long a world event at a place stays noticeable there:
// someone who arrives within this many minutes still learns what happened.
// Town-wide events (no place) reach everyone once, however late.
const EventLinger = 6 * 60

// New builds a simulation of t with every character asleep at home.
func New(t *town.Town, client llm.Client, e embed.Embedder, log *event.Log, cfg Config) *Sim {
	if cfg.TickMinutes <= 0 {
		cfg.TickMinutes = 30
	}
	if cfg.MaxLines <= 0 {
		cfg.MaxLines = 6
	}
	if cfg.Days <= 0 {
		cfg.Days = 1
	}
	if cfg.Warn == nil {
		cfg.Warn = func(error) {}
	}
	sort.SliceStable(cfg.Events, func(i, j int) bool { return cfg.Events[i].At < cfg.Events[j].At })
	s := &Sim{
		Town:   t,
		Log:    log,
		cfg:    cfg,
		client: client,
		rng:    rand.New(rand.NewPCG(cfg.Seed, 0x5ea11)),
		byName: map[string]*agent.Agent{},
		cursor: map[string]int{},
		awake:  map[string]bool{},
		heard:  map[string]map[int]bool{},
	}
	prefix := agent.Prefix(t)
	for _, c := range t.Characters {
		a := agent.New(c, t, client, e, prefix)
		s.Agents = append(s.Agents, a)
		s.byName[c.Name] = a
	}
	return s
}

// Run steps the simulation to the end of the configured days.
func (s *Sim) Run(ctx context.Context) error {
	end := clock.Time(s.cfg.Days * clock.MinutesPerDay)
	for s.Now < end {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.Step(ctx); err != nil {
			return err
		}
	}
	return nil
}

// Step advances the simulation by one tick.
func (s *Sim) Step(ctx context.Context) error {
	now := s.Now
	if err := s.wakeAndSleep(ctx, now); err != nil {
		return err
	}
	if err := s.follow(now); err != nil {
		return err
	}
	if err := s.fireScheduled(now); err != nil {
		return err
	}
	if err := s.act(ctx, now); err != nil {
		return err
	}
	for _, a := range s.Agents {
		if _, err := a.Flush(ctx); errors.Is(err, agent.ErrRatingMismatch) {
			s.cfg.Warn(err)
		} else if err != nil {
			return err
		}
	}
	s.Now = now.Add(s.cfg.TickMinutes)
	if s.Now.Day() != now.Day() {
		if err := s.digest(ctx, now); err != nil {
			return err
		}
		if s.cfg.OnDayEnd != nil {
			s.cfg.OnDayEnd(now.Day())
		}
	}
	return nil
}

// digest closes a day with the narrator's summary of it, logged as a digest
// event at the day's last tick. Plans and moves are left out of the prompt:
// they are routine and would crowd out what people said and did.
func (s *Sim) digest(ctx context.Context, now clock.Time) error {
	var lines []string
	for _, e := range s.Log.All() {
		if e.Time.Day() != now.Day() {
			continue
		}
		switch e.Kind {
		case event.KindSay, event.KindWorld, event.KindDo:
			lines = append(lines, e.String())
		}
	}
	text, err := agent.Digest(ctx, s.client, agent.Prefix(s.Town), now.Day(), lines)
	if err != nil {
		return err
	}
	return s.emit(event.Event{Time: now, Kind: event.KindDigest, Text: text})
}

// wakeAndSleep handles the transitions in and out of the waking day: a
// character who wakes up plans the day; one who falls asleep goes home.
func (s *Sim) wakeAndSleep(ctx context.Context, now clock.Time) error {
	for _, a := range s.Agents {
		awake := a.Awake(now)
		switch {
		case awake && !s.awake[a.Name()]:
			summary, err := a.PlanDay(ctx, now)
			if err != nil {
				return err
			}
			a.Activity = "wakes up"
			a.ForgetPresence()
			if err := s.emit(event.Event{Time: now, Kind: event.KindPlan, Actor: a.Name(), Location: a.Location, Text: "plans the day: " + summary}); err != nil {
				return err
			}
		case !awake && s.awake[a.Name()]:
			if a.Location != a.Char.Home {
				a.Location = a.Char.Home
				if err := s.emit(event.Event{Time: now, Kind: event.KindMove, Actor: a.Name(), Location: a.Location, Text: "goes home to sleep"}); err != nil {
					return err
				}
			}
			a.Activity = "sleeping"
			a.ForgetPresence()
		}
		s.awake[a.Name()] = awake
	}
	return nil
}

// follow moves awake agents along their plan (or an active detour).
func (s *Sim) follow(now clock.Time) error {
	for _, a := range s.Agents {
		if !s.awake[a.Name()] {
			continue
		}
		activity, location := a.IntendedActivity(now)
		moved, changed := location != a.Location, activity != a.Activity
		a.Location, a.Activity = location, activity
		var e event.Event
		switch {
		case moved && changed:
			// One line for the common case so the day log reads as prose.
			a.ForgetPresence()
			e = event.Event{Kind: event.KindMove, Text: "goes to " + a.LocationName(location) + " and " + activity}
		case moved:
			a.ForgetPresence()
			e = event.Event{Kind: event.KindMove, Text: "goes to " + a.LocationName(location)}
		case changed:
			e = event.Event{Kind: event.KindDo, Text: activity}
		default:
			continue
		}
		e.Time, e.Actor, e.Location = now, a.Name(), location
		if err := s.emit(e); err != nil {
			return err
		}
	}
	return nil
}

// act lets each awake agent, in a seeded order, perceive its surroundings and
// react. Agents who took part in a conversation this tick do not act again.
func (s *Sim) act(ctx context.Context, now clock.Time) error {
	order := s.shuffled()
	busy := map[string]bool{}
	for _, a := range order {
		if !s.awake[a.Name()] || busy[a.Name()] {
			continue
		}
		p := s.perception(a, now)
		if !a.Perceive(now, p) {
			continue
		}
		d, err := a.Decide(ctx, now, p)
		if err != nil {
			return err
		}
		switch d.Action {
		case "do":
			until := now.Add(s.cfg.TickMinutes)
			if blk, ok := a.CurrentBlock(now); ok {
				until = now.StartOfDay().Add(blk.End)
			}
			a.SetDetour(d.Activity, until)
			a.Activity = d.Activity
			if err := s.emit(event.Event{Time: now, Kind: event.KindDo, Actor: a.Name(), Location: a.Location, Text: d.Activity}); err != nil {
				return err
			}
		case "talk":
			b := s.byName[d.Target]
			if b == nil || busy[b.Name()] || b.Location != a.Location {
				continue
			}
			lines, err := agent.Converse(ctx, now, a, b, d.Opener, s.cfg.MaxLines)
			if err != nil {
				return err
			}
			for _, l := range lines {
				target := b.Name()
				if l.Speaker == b.Name() {
					target = a.Name()
				}
				if err := s.emit(event.Event{Time: now, Kind: event.KindSay, Actor: l.Speaker, Target: target, Location: a.Location, Text: l.Text}); err != nil {
					return err
				}
			}
			busy[a.Name()], busy[b.Name()] = true, true
			// Neither participant should perceive their own conversation
			// as news next tick; they already remember the transcript.
			s.cursor[a.Name()], s.cursor[b.Name()] = s.Log.Len(), s.Log.Len()
		}
	}
	return nil
}

// perception gathers who else is at a's location, what others have done
// there since a last looked, and world events a has not yet heard of.
func (s *Sim) perception(a *agent.Agent, now clock.Time) agent.Perception {
	var p agent.Perception
	for _, b := range s.Agents {
		if b != a && s.awake[b.Name()] && b.Location == a.Location {
			p.Present = append(p.Present, b.Name())
		}
	}
	sort.Strings(p.Present)
	for _, e := range s.Log.Since(s.cursor[a.Name()]) {
		if e.Actor == a.Name() || e.Target == a.Name() {
			continue
		}
		switch e.Kind {
		case event.KindDo:
			if e.Location == a.Location {
				p.Events = append(p.Events, fmt.Sprintf("%s %s.", e.Actor, e.Text))
			}
		case event.KindSay:
			if e.Location == a.Location {
				p.Events = append(p.Events, fmt.Sprintf("I overheard %s say to %s: %q", e.Actor, e.Target, e.Text))
			}
		}
	}
	s.cursor[a.Name()] = s.Log.Len()
	p.Events = append(p.Events, s.worldNews(a, now)...)
	return p
}

// worldNews returns the world events a perceives now, each once: town-wide
// ones whenever a is next awake, located ones while a is at that place within
// EventLinger of the event. One that happened before this tick is told as
// such, so a late arrival knows it is not happening right now.
func (s *Sim) worldNews(a *agent.Agent, now clock.Time) []string {
	heard := s.heard[a.Name()]
	if heard == nil {
		heard = map[int]bool{}
		s.heard[a.Name()] = heard
	}
	var out []string
	for _, e := range s.world {
		if heard[e.Seq] {
			continue
		}
		if e.Location != "" && (e.Location != a.Location || now-e.Time >= EventLinger) {
			continue
		}
		heard[e.Seq] = true
		switch {
		case e.Time == now:
			out = append(out, e.Text)
		case e.Time.Day() == now.Day():
			out = append(out, fmt.Sprintf("Earlier today, at %s: %s", e.Time.Clock(), e.Text))
		default:
			out = append(out, fmt.Sprintf("On day %d at %s: %s", e.Time.Day(), e.Time.Clock(), e.Text))
		}
	}
	return out
}

func (s *Sim) shuffled() []*agent.Agent {
	out := append([]*agent.Agent(nil), s.Agents...)
	s.rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func (s *Sim) emit(e event.Event) error {
	e, err := s.Log.Append(e)
	if err != nil {
		return err
	}
	if e.Kind == event.KindWorld {
		s.world = append(s.world, e)
	}
	if s.cfg.OnEvent != nil {
		s.cfg.OnEvent(e)
	}
	return nil
}
