# smalltown guide

The README covers getting a run going. This page has the rest: every flag, the backends,
what a run directory holds, how replay and resume work, and where the code for each part
lives.

## Commands

```sh
smalltown run    [flags]              # simulate, print the day log
smalltown replay <run-dir> [flags]    # same story from the recording, no model calls
```

| Flag | Default | Meaning |
|------|---------|---------|
| `--town` | `towns/default.yaml` | town definition |
| `--days` | `1` | simulated days (with `--resume`: the new total) |
| `--tick` | `30` | simulated minutes per step |
| `--seed` | `1` | orders the characters each step and seeds the scripted model |
| `--model` | `fake` | `fake` (scripted, no model), `ollama` or `claude` |
| `--cheap-model` | per backend | model for plans, decisions and importance ratings |
| `--smart-model` | per backend | model for conversations and the daily digest |
| `--out` | none | directory to save the run in |
| `--resume` | none | run directory to continue (see below) |
| `--event` | none | director event, `"<day> <HH:MM> [@place] <text>"`, repeatable |
| `--lines` | `6` | most lines in one conversation (a speaker can close it from line 4 on) |
| `--verbose` | off | print events as they happen |

`stderr` gets one line per day with the number of model calls and tokens, split into the
cheap and smart tiers. In scripted mode the token numbers are estimates.

## Backends

- **fake** (default): `agent.NewScripted`. Plans are a routine built from each
  character's home and work with two random stops; decisions start a conversation about
  half the time when someone is around; lines come from a short stock list; importance
  is a keyword score; the digest counts conversations. It is deterministic from the seed.
- **ollama**: talks to `http://localhost:11434` (or `OLLAMA_HOST`) with structured JSON
  output. Default model `qwen2.5:3b` for both tiers. The 3B model follows the schemas but
  makes things up freely; 7B is better and much slower on a CPU (about 20 s a call on a
  12-core laptop). One call may take up to 15 minutes before it fails.
- **claude**: Anthropic API, `ANTHROPIC_API_KEY` from the environment. Defaults are a
  Haiku model for the cheap tier and an Opus model for the smart tier. The shared town
  prompt is sent as a cached prefix. This backend is covered by unit tests against a fake
  HTTP server; it has not been run against the live API.

## A run directory

`--out runs/x` writes:

- `events.jsonl`: every event (`plan`, `move`, `do`, `say`, `world`, `digest`) with its
  simulated time, actor, target and place. This is the source of truth; the day log and
  the timeline picture are drawn from it.
- `calls.jsonl`: every live model call, the full request and the answer, matched later
  by a hash of the request.
- `memories.jsonl`: each character's memory stream at the end, with importance scores.
- `run.json`: seed, days, tick, line budget, director events and backend.
- `town.yaml`: a copy of the town used.

## Replay and resume

`replay` runs the simulation again but answers every model call from `calls.jsonl`. The
settings come from `run.json`, so `smalltown replay runs/x` needs no flags; a flag that
contradicts the recording is refused, because the requests would change and the replay
would stop with "run diverged".

`run --resume runs/x --days N` replays the recording first, then keeps going live until
day N and appends the new calls. Only live calls are appended, so a resumed run's
recording is the same as if it had been run in one go, and it can be resumed again.

## How a step works

1. **Wake and sleep.** A character who wakes plans the day as 4 to 8 blocks; one who
   falls asleep goes home.
2. **Follow the plan.** Everyone moves to their current block's place and activity.
3. **Director events** fire when their time comes. One with a place stays noticeable there
   for six hours: whoever arrives later learns it happened earlier ("Earlier today, at
   12:00: …"). One without a place reaches everyone once, the next time they are awake.
4. **Perceive and decide**, in an order shuffled from the seed. A character only asks the
   model when something changed (someone arrived, something happened nearby). The answer
   is continue, do something else, or talk to someone present. Two characters talk at
   most once every three hours. In a conversation every line is its own model call,
   the opening line included, written by the speaker for the person they are talking to.
5. **Remember.** New observations are rated for importance in one batched call and
   added to memory. Director events a character hears of are kept at importance 8
   without rating, and the last three from the past day are listed as "News you have
   heard" in their decisions and conversations, so news gets passed on.

At the last step of a day the narrator writes the digest from that day's conversations,
world events and detours (at most 60 lines, keeping world events).

Memory retrieval scores each memory by recency, importance and relevance (feature-hashing
embeddings, no model needed) and passes the best ones into plans, decisions and
conversations.

## Code layout

| Package | What it does |
|---------|--------------|
| `cmd/smalltown` | CLI, backend choice, run directory |
| `internal/sim` | the step loop and director events |
| `internal/agent` | prompts and schemas for plan, decide, converse, rate, digest; the scripted backend |
| `internal/memory` | memory stream and retrieval |
| `internal/llm` | client interface, schemas, usage meter; `fake`, `ollama`, `claude`, `record` |
| `internal/event`, `internal/daylog` | event log and the text day log |
| `internal/town`, `internal/clock`, `internal/embed` | town YAML, simulated time, embeddings |
| `tools/timeline` | draws one day of a run as an SVG |

## The README picture

```sh
make picture
```

records `runs/picture` (scripted, seed 3, a barge at noon on day 2), draws day 2 to
`docs/timeline.svg` and renders `docs/timeline.png` with headless Chrome or Chromium.
To draw another run: `go run ./tools/timeline -day 1 runs/x > day1.svg`.

## Not built yet

A map view, reflections (characters forming beliefs from their memories), relationships
that change over time, and towns larger than five characters.
