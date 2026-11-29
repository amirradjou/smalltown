// Command timeline draws one day of a recorded run as an SVG: a row per
// resident coloured by where they are, a link for every conversation, world
// events, a few overheard lines and the day's digest. It reads only the run
// directory (events.jsonl, town.yaml, run.json), so the picture is the
// program's own output.
//
//	go run ./tools/timeline -day 2 runs/demo > docs/timeline.svg
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/amirradjou/smalltown/internal/clock"
	"github.com/amirradjou/smalltown/internal/event"
	"github.com/amirradjou/smalltown/internal/town"
)

func main() {
	day := flag.Int("day", 1, "which day to draw")
	mode := flag.String("mode", "", "caption for how the run was made (default: from run.json)")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: timeline [-day N] <run-dir>")
		os.Exit(2)
	}
	if err := draw(os.Stdout, flag.Arg(0), *day, *mode); err != nil {
		fmt.Fprintln(os.Stderr, "timeline:", err)
		os.Exit(1)
	}
}

const (
	width    = 1200
	left     = 170 // name column
	right    = 30
	startMin = 4 * 60
	endMin   = 24 * 60
	rowTop   = 120
	rowH     = 46
	barH     = 26
)

var placeColours = map[string]string{
	"cafe":   "#d9822b",
	"bakery": "#c9a227",
	"store":  "#4a8fc4",
	"clinic": "#5bab8a",
	"park":   "#7bb661",
	"bridge": "#9b7cc4",
}

const homeColour = "#cfc6b8"

func x(min int) float64 {
	return left + float64(min-startMin)*float64(width-left-right)/float64(endMin-startMin)
}

type segment struct {
	start, end int
	location   string
}

type talk struct {
	at   int
	a, b string
}

func draw(w io.Writer, dir string, day int, mode string) error {
	tn, err := town.Load(filepath.Join(dir, "town.yaml"))
	if err != nil {
		return err
	}
	events, err := readEvents(filepath.Join(dir, "events.jsonl"))
	if err != nil {
		return err
	}
	seed := ""
	if b, err := os.ReadFile(filepath.Join(dir, "run.json")); err == nil {
		var rc struct {
			Seed  uint64 `json:"seed"`
			Model string `json:"model"`
		}
		if json.Unmarshal(b, &rc) == nil {
			seed = fmt.Sprintf("seed %d", rc.Seed)
			if mode == "" {
				mode = map[string]string{"fake": "scripted mode, no model", "ollama": "local model (Ollama)", "claude": "Claude"}[rc.Model]
			}
		}
	}

	var today []event.Event
	for _, e := range events {
		if e.Time.Day() == day {
			today = append(today, e)
		}
	}
	if len(today) == 0 {
		return fmt.Errorf("no events on day %d", day)
	}

	segs := map[string][]segment{}
	var talks []talk
	var world []event.Event
	var digest string
	seenTalk := map[string]bool{}
	open := map[string]*segment{}
	closeSeg := func(name string, at int) {
		if s := open[name]; s != nil {
			s.end = at
			if s.end > s.start {
				segs[name] = append(segs[name], *s)
			}
			delete(open, name)
		}
	}
	for _, e := range today {
		at := e.Time.MinuteOfDay()
		switch e.Kind {
		case event.KindPlan:
			closeSeg(e.Actor, at)
			open[e.Actor] = &segment{start: at, location: e.Location}
		case event.KindMove:
			closeSeg(e.Actor, at)
			if e.Text != "goes home to sleep" {
				open[e.Actor] = &segment{start: at, location: e.Location}
			}
		case event.KindSay:
			a, b := e.Actor, e.Target
			if b < a {
				a, b = b, a
			}
			key := fmt.Sprint(at, a, b)
			if !seenTalk[key] {
				seenTalk[key] = true
				talks = append(talks, talk{at: at, a: a, b: b})
			}
		case event.KindWorld:
			world = append(world, e)
		case event.KindDigest:
			digest = e.Text
		}
	}
	for _, c := range tn.Characters {
		closeSeg(c.Name, c.SleepMinute())
	}

	rowOf := map[string]int{}
	for i, c := range tn.Characters {
		rowOf[c.Name] = i
	}
	rowY := func(i int) float64 { return rowTop + float64(i*rowH) }

	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	esc := html.EscapeString

	overheard := overheardLines(today, world)
	legendY := rowY(len(tn.Characters)) + 18
	textY := legendY + 50
	digestLines := wrap(digest, 120)
	height := int(textY) + 30 + 22*len(digestLines)
	if len(overheard) > 0 {
		height += 40 + 22*len(overheard)
	}

	p(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" font-family="Inter, 'Helvetica Neue', Arial, sans-serif">`+"\n", width, height, width, height)
	p(`<rect width="100%%" height="100%%" fill="#fbf8f3"/>` + "\n")
	p(`<text x="%d" y="44" font-size="24" font-weight="700" fill="#2b2622">%s, day %d</text>`+"\n", left-140, esc(tn.Name), day)
	sub := "one row per resident, coloured by where they are; dark links are conversations"
	if mode != "" || seed != "" {
		sub = strings.Trim(strings.Join([]string{seed, mode}, ", "), ", ") + " · " + sub
	}
	p(`<text x="%d" y="70" font-size="14" fill="#6b625a">%s</text>`+"\n", left-140, esc(sub))

	// Hour grid.
	for h := startMin / 60; h <= endMin/60; h += 2 {
		xx := x(h * 60)
		p(`<line x1="%.1f" y1="%d" x2="%.1f" y2="%.1f" stroke="#e6dfd4"/>`+"\n", xx, rowTop-14, xx, rowY(len(tn.Characters))-10)
		p(`<text x="%.1f" y="%d" font-size="12" fill="#8a8178" text-anchor="middle">%02d:00</text>`+"\n", xx, rowTop-20, h%24)
	}

	// Rows.
	for i, c := range tn.Characters {
		y := rowY(i)
		p(`<text x="%d" y="%.1f" font-size="15" fill="#2b2622" text-anchor="end">%s</text>`+"\n", left-14, y+barH/2+5, esc(c.Name))
		p(`<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" stroke="#d8d0c4" stroke-dasharray="2 4"/>`+"\n", left, y+barH/2, width-right, y+barH/2)
		for _, s := range segs[c.Name] {
			col := placeColours[s.location]
			if col == "" {
				col = homeColour
			}
			p(`<rect x="%.1f" y="%.1f" width="%.1f" height="%d" rx="4" fill="%s"><title>%s %s–%s</title></rect>`+"\n",
				x(s.start)+1, y, x(s.end)-x(s.start)-2, barH, col, esc(placeName(tn, s.location)), clock.Time(s.start).Clock(), clock.Time(s.end).Clock())
		}
	}

	// World events.
	for _, e := range world {
		xx := x(e.Time.MinuteOfDay())
		p(`<line x1="%.1f" y1="%d" x2="%.1f" y2="%.1f" stroke="#b3403a" stroke-width="2" stroke-dasharray="6 4"/>`+"\n", xx, rowTop-10, xx, rowY(len(tn.Characters))-12)
		p(`<text x="%.1f" y="%d" font-size="13" font-weight="600" fill="#b3403a">%s %s</text>`+"\n", xx+6, rowTop-34, e.Time.Clock(), esc(e.Text))
	}

	// Conversations.
	for _, t := range talks {
		xx := x(t.at) + 6
		ya, yb := rowY(rowOf[t.a])+barH/2, rowY(rowOf[t.b])+barH/2
		p(`<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#2b2622" stroke-width="2"/>`+"\n", xx, ya, xx, yb)
		p(`<circle cx="%.1f" cy="%.1f" r="4.5" fill="#2b2622"/><circle cx="%.1f" cy="%.1f" r="4.5" fill="#2b2622"/>`+"\n", xx, ya, xx, yb)
	}

	// Legend.
	lx := float64(left)
	for _, l := range tn.Locations {
		col, ok := placeColours[l.ID]
		if !ok {
			continue
		}
		p(`<rect x="%.1f" y="%.1f" width="14" height="14" rx="3" fill="%s"/><text x="%.1f" y="%.1f" font-size="13" fill="#4a433d">%s</text>`+"\n", lx, legendY, col, lx+20, legendY+12, esc(l.Name))
		lx += 30 + 7.2*float64(len(l.Name))
	}
	p(`<rect x="%.1f" y="%.1f" width="14" height="14" rx="3" fill="%s"/><text x="%.1f" y="%.1f" font-size="13" fill="#4a433d">at home</text>`+"\n", lx, legendY, homeColour, lx+20, legendY+12)

	y := textY
	if len(overheard) > 0 {
		p(`<text x="%d" y="%.1f" font-size="14" font-weight="700" fill="#2b2622">Overheard</text>`+"\n", left-140, y)
		y += 24
		for _, l := range overheard {
			p(`<text x="%d" y="%.1f" font-size="14" fill="#4a433d">%s</text>`+"\n", left-140, y, esc(l))
			y += 22
		}
		y += 18
	}
	if digest != "" {
		p(`<text x="%d" y="%.1f" font-size="14" font-weight="700" fill="#2b2622">Digest for the day</text>`+"\n", left-140, y)
		y += 24
		for _, l := range digestLines {
			p(`<text x="%d" y="%.1f" font-size="14" fill="#4a433d">%s</text>`+"\n", left-140, y, esc(l))
			y += 22
		}
	}
	p("</svg>\n")
	_, err = io.WriteString(w, b.String())
	return err
}

// overheardLines picks one conversation to quote: the first after a world
// event if there was one, otherwise the day's longest.
func overheardLines(today []event.Event, world []event.Event) []string {
	type conv struct{ lines []event.Event }
	var convs []conv
	for i, e := range today {
		if e.Kind != event.KindSay {
			continue
		}
		if i > 0 && today[i-1].Kind == event.KindSay && sameTalk(today[i-1], e) {
			convs[len(convs)-1].lines = append(convs[len(convs)-1].lines, e)
			continue
		}
		convs = append(convs, conv{lines: []event.Event{e}})
	}
	if len(convs) == 0 {
		return nil
	}
	// The longest conversation; on a tie, the first one at or after the
	// day's first world event, else the earliest.
	after := func(c conv) bool { return len(world) > 0 && c.lines[0].Time >= world[0].Time }
	pick := 0
	for i, c := range convs[1:] {
		best := convs[pick]
		if len(c.lines) > len(best.lines) || (len(c.lines) == len(best.lines) && after(c) && !after(best)) {
			pick = i + 1
		}
	}
	var out []string
	for _, e := range convs[pick].lines[:min(4, len(convs[pick].lines))] {
		out = append(out, fmt.Sprintf("%s  %s: “%s”", e.Time.Clock(), e.Actor, e.Text))
	}
	return out
}

// sameTalk reports whether two said lines belong to one conversation: same
// tick, same place, same two people (as in internal/daylog).
func sameTalk(a, b event.Event) bool {
	if a.Time != b.Time || a.Location != b.Location {
		return false
	}
	return (a.Actor == b.Actor && a.Target == b.Target) || (a.Actor == b.Target && a.Target == b.Actor)
}

func placeName(tn *town.Town, id string) string {
	if l, ok := tn.Location(id); ok {
		return l.Name
	}
	return id
}

func wrap(s string, n int) []string {
	var lines []string
	line := ""
	for _, w := range strings.Fields(s) {
		if line != "" && len(line)+1+len(w) > n {
			lines = append(lines, line)
			line = w
			continue
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

func readEvents(path string) ([]event.Event, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []event.Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var e event.Event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, e)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("empty event log")
	}
	return out, nil
}
