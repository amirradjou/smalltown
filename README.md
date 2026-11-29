# smalltown

A small town of five characters who plan their days, walk between places, talk to each
other and remember what happened. Each character's choices come from a language model
(or a scripted stand-in), and every run can be replayed exactly from its recording.

![One simulated day in Ashford Hollow: a row per resident coloured by where they are, conversation links, a barge running aground at noon, an overheard exchange and the day's digest](docs/timeline.png)

*Day 2 of a run in scripted mode (no model), seed 3, with one event added by hand: a
barge runs aground at noon. Drawn from the run's own event log with `make picture`.*

## Try it

You need Go 1.26. No model or API key is needed for the default scripted mode.

```sh
git clone https://github.com/amirradjou/smalltown
cd smalltown
make build
./bin/smalltown run --seed 3 --days 2 --event "2 12:00 @bridge A barge runs aground." --out runs/demo
```

That prints two simulated days and saves the run in `runs/demo`. Around noon on day 2:

```
12:00 @bridge [world] A barge runs aground.
12:00 @bridge June Castellanos tidies up for a while
12:00 @cafe Mira Okafor → Tomas Berg: "Tomas! Haven't seen you in a while."
    12:00 @cafe Tomas Berg → Mira Okafor: "Right. I'd best get back."
    12:00 @cafe Mira Okafor → Tomas Berg: "Can't complain. Well, I could."
    12:00 @cafe Tomas Berg → Mira Okafor: "Did you hear about the bridge?"
```

Replay it without calling any model, or continue it for more days:

```sh
./bin/smalltown replay runs/demo
./bin/smalltown run --days 3 --resume runs/demo
```

## With a real model

The scripted mode answers with fixed rules and stock lines, so the dialogue is flat. For
real dialogue, run a local model with [Ollama](https://ollama.com):

```sh
ollama pull qwen2.5:3b
./bin/smalltown run --model ollama --days 1 --tick 60 --out runs/local
```

On a laptop CPU this takes a while: each call takes many seconds and a day is a few
dozen calls, or about a hundred with `qwen2.5:7b` and 30-minute steps (half an hour or more). `--model claude` uses the Anthropic API with `ANTHROPIC_API_KEY` set; that backend
has unit tests but has not yet been run against the live API.

## What happens in a run

Each character wakes up and plans the day as a few blocks (where to be, what to do).
Every 30 simulated minutes they follow the plan, notice who else is there and what
changed, and decide whether to keep going, do something else or start a conversation. What they see and say goes into their memory, rated for importance;
later prompts pull in the memories that are recent, important and relevant. At the end of
each day a narrator writes a short digest.

Everything that happens is written to an event log, and every model call is recorded with
its answer. Replaying looks each call up in the recording instead of asking the model, so a
replay prints the same story for free.

A run directory holds:

| File | What it is |
|------|------------|
| `events.jsonl` | every event, in order |
| `calls.jsonl` | every model call and its answer |
| `memories.jsonl` | each character's memories at the end |
| `run.json`, `town.yaml` | the settings and the town, so replay needs no flags |

The town is `towns/default.yaml`: five residents of Ashford Hollow with jobs, routines,
histories and opinions of each other. Copy it and pass `--town` to make your own.

More detail on flags, backends, the run format and how the pieces fit is in
[docs/GUIDE.md](docs/GUIDE.md).

## Development

```sh
make test   # go test ./...
make lint   # gofmt + go vet
```

MIT licence.
