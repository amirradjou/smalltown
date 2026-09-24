// Command smalltown runs a small simulated town of LLM-driven characters.
//
//	smalltown run    --town towns/default.yaml --days 1 --model fake --out runs/first
//	smalltown replay runs/first
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/amirradjou/smalltown/internal/agent"
	"github.com/amirradjou/smalltown/internal/daylog"
	"github.com/amirradjou/smalltown/internal/embed"
	"github.com/amirradjou/smalltown/internal/event"
	"github.com/amirradjou/smalltown/internal/llm"
	"github.com/amirradjou/smalltown/internal/llm/claude"
	"github.com/amirradjou/smalltown/internal/llm/ollama"
	"github.com/amirradjou/smalltown/internal/llm/record"
	"github.com/amirradjou/smalltown/internal/sim"
	"github.com/amirradjou/smalltown/internal/town"
)

const usage = `usage:
  smalltown run    [flags]     simulate one or more days and print the day log
  smalltown replay <run-dir>   re-run a recorded run without calling a model

run flags:
`

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "smalltown:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return errors.New("missing command")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	switch args[0] {
	case "run":
		return runCmd(ctx, args[1:], stdout, stderr)
	case "replay":
		return replayCmd(ctx, args[1:], stdout, stderr)
	default:
		fmt.Fprint(stderr, usage)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

type options struct {
	town       string
	days       int
	tick       int
	seed       uint64
	model      string
	cheapModel string
	smartModel string
	out        string
	resume     string
	verbose    bool
	lines      int
	events     multiFlag
}

// multiFlag collects a repeatable string flag.
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, "; ") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

func flags(name string, o *options) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.StringVar(&o.town, "town", "towns/default.yaml", "town definition (YAML)")
	fs.IntVar(&o.days, "days", 1, "simulated days to run")
	fs.IntVar(&o.tick, "tick", 30, "simulated minutes per tick")
	fs.Uint64Var(&o.seed, "seed", 1, "seed for the simulation and the fake model")
	fs.StringVar(&o.model, "model", "fake", "model backend: fake (scripted, no model), ollama or claude")
	fs.StringVar(&o.cheapModel, "cheap-model", "", "model for routine calls (ollama: qwen2.5:3b, claude: "+claude.DefaultCheapModel+")")
	fs.StringVar(&o.smartModel, "smart-model", "", "model for conversations and reflections (ollama: the cheap model, claude: "+claude.DefaultSmartModel+")")
	fs.StringVar(&o.out, "out", "", "directory to write events.jsonl, calls.jsonl and memories.jsonl to (default: none)")
	fs.StringVar(&o.resume, "resume", "", "run directory to continue: replays its recording, then runs the remaining days live and appends to it")
	fs.BoolVar(&o.verbose, "verbose", false, "print events as they happen")
	fs.IntVar(&o.lines, "lines", 6, "maximum lines per conversation")
	fs.Var(&o.events, "event", "director event \"<day> <HH:MM> [@location] <text>\" (repeatable)")
	return fs
}

func runCmd(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	var o options
	fs := flags("run", &o)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if o.resume != "" {
		if o.out != "" && o.out != o.resume {
			return errors.New("run: --resume and --out must be the same directory")
		}
		o.out = o.resume
		if _, err := os.Stat(filepath.Join(o.resume, "town.yaml")); err == nil && !isSet(fs, "town") {
			o.town = filepath.Join(o.resume, "town.yaml")
		}
	}
	tn, err := town.Load(o.town)
	if err != nil {
		return err
	}
	client, err := newClient(o, tn)
	if err != nil {
		return err
	}
	if o.out == "" {
		return simulate(ctx, o, record.NewRecorder(client, io.Discard), nil, stdout, stderr)
	}

	if err := os.MkdirAll(o.out, 0o755); err != nil {
		return err
	}
	callsPath := filepath.Join(o.out, "calls.jsonl")
	replayed := 0
	if o.resume != "" {
		prior, err := os.Open(callsPath)
		if err != nil {
			return fmt.Errorf("resume: %w", err)
		}
		rs, err := record.NewResumer(prior, client)
		prior.Close()
		if err != nil {
			return err
		}
		client, replayed = rs, rs.Replayed()
		fmt.Fprintf(stderr, "resuming %s: replaying %d recorded calls first\n", o.resume, replayed)
	}
	cf, err := os.OpenFile(callsPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer cf.Close()
	if o.resume == "" {
		if err := cf.Truncate(0); err != nil {
			return err
		}
	}
	ef, err := os.Create(filepath.Join(o.out, "events.jsonl"))
	if err != nil {
		return err
	}
	defer ef.Close()
	if err := os.WriteFile(filepath.Join(o.out, "town.yaml"), mustRead(o.town), 0o644); err != nil {
		return err
	}
	return simulate(ctx, o, record.NewRecorderAt(client, cf, replayed), ef, stdout, stderr)
}

func replayCmd(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("replay: missing run directory")
	}
	dir := args[0]
	var o options
	fs := flags("replay", &o)
	fs.SetOutput(stderr)
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	f, err := os.Open(filepath.Join(dir, "calls.jsonl"))
	if err != nil {
		return err
	}
	defer f.Close()
	rp, err := record.NewReplayer(f)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "town.yaml")); err == nil && !isSet(fs, "town") {
		o.town = filepath.Join(dir, "town.yaml")
	}
	if err := simulate(ctx, o, rp, nil, stdout, stderr); err != nil {
		return err
	}
	if n := rp.Remaining(); n > 0 {
		fmt.Fprintf(stderr, "warning: %d recorded calls were not replayed (flags differ from the original run?)\n", n)
	}
	return nil
}

func simulate(ctx context.Context, o options, client llm.Client, events io.Writer, stdout, stderr io.Writer) error {
	tn, err := town.Load(o.town)
	if err != nil {
		return err
	}
	var scheduled []sim.Scheduled
	for _, e := range o.events {
		ev, err := sim.ParseScheduled(e)
		if err != nil {
			return err
		}
		scheduled = append(scheduled, ev)
	}
	meter := llm.NewMeter(client)
	log := event.New(events)
	cfg := sim.Config{
		Days:        o.days,
		TickMinutes: o.tick,
		Seed:        o.seed,
		MaxLines:    o.lines,
		Events:      scheduled,
		Warn:        func(err error) { fmt.Fprintln(stderr, "warning:", err) },
		OnDayEnd: func(day int) {
			u := meter.Reset()
			var total llm.Usage
			for _, x := range u {
				total = total.Add(x)
			}
			fmt.Fprintf(stderr, "day %d: %d model calls, %d in / %d out tokens (cheap %d calls, smart %d calls, cache read %d)\n",
				day, total.Calls, total.InputTokens, total.OutputTokens, u[llm.Cheap].Calls, u[llm.Smart].Calls, total.CacheReadTokens)
		},
	}
	if o.verbose {
		cfg.OnEvent = func(e event.Event) { fmt.Fprintln(stderr, e) }
	}
	s := sim.New(tn, meter, embed.NewHash(0), log, cfg)
	fmt.Fprintf(stderr, "%s: %d characters, %d day(s), tick %dm, seed %d, model %s\n", tn.Name, len(tn.Characters), o.days, o.tick, o.seed, o.model)
	if err := s.Run(ctx); err != nil {
		return err
	}
	if o.out != "" {
		if err := writeMemories(filepath.Join(o.out, "memories.jsonl"), s); err != nil {
			return err
		}
	}
	return daylog.Write(stdout, log.All())
}

// writeMemories dumps every character's memory stream, one JSON line each,
// so a run can be inspected ("why did Mira do that?").
func writeMemories(path string, s *sim.Sim) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, a := range s.Agents {
		for _, m := range a.Memory.All() {
			if err := enc.Encode(m); err != nil {
				return err
			}
		}
	}
	return nil
}

func newClient(o options, tn *town.Town) (llm.Client, error) {
	switch o.model {
	case "fake":
		return agent.NewScripted(tn, o.seed), nil
	case "ollama":
		cheap := o.cheapModel
		if cheap == "" {
			cheap = "qwen2.5:3b"
		}
		c := ollama.New("", cheap)
		if o.smartModel != "" {
			c.Models[llm.Smart] = o.smartModel
		}
		c.Seed = int(o.seed)
		return c, nil
	case "claude":
		c := claude.New()
		if o.cheapModel != "" {
			c.Models[llm.Cheap] = o.cheapModel
		}
		if o.smartModel != "" {
			c.Models[llm.Smart] = o.smartModel
		}
		return c, nil
	default:
		return nil, fmt.Errorf("unknown model backend %q", o.model)
	}
}

func isSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

func mustRead(path string) []byte {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return b
}
