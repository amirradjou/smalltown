# smalltown

A small simulated town of LLM-driven characters who have memories, daily routines,
relationships and goals. You don't write the stories — you watch them emerge, nudge
events, and replay the good ones from a seed.

## What it is

- A 2D map (a few streets, a café, a bakery, a park, homes) rendered in the browser or a
  terminal UI.
- 15–25 characters. Each has a short biography, a memory stream, a daily plan, and
  opinions about the others.
- A simulation clock drives everything: characters wake, plan their day, move around, run
  into each other, talk, remember what happened, and revise their plans.
- The "director" (you) can inject events — *the bakery burns down*, *a stranger arrives*,
  *it rains for a week* — and watch how the town reacts.
- Every run is deterministic from a seed plus the recorded model responses, so a story
  worth keeping can be replayed exactly and shared.

Inspiration: the *Generative Agents* ("Smallville") paper, rebuilt as something cheap
enough to leave running for days.

## Why build it

Because emergent drama you didn't script is fun to watch, and because it forces every
hard problem in agent engineering at once: memory retrieval, keeping many agents cheap,
shared context that must cache well, and deterministic replay of non-deterministic actors.

## How it works (planned)

```
clock tick ──► for each character:
                 perceive (who/what is nearby)
                 retrieve memories (recency × importance × relevance)
                 decide (continue plan | react | converse)  ──► Claude, strict tool schema
                 act (move / talk / do)
                 remember (write memory, score importance)
               ──► world state + event log ──► renderer / replay file
```

- **Memory**: each character keeps an append-only memory stream; retrieval scores by
  recency, importance (model-rated once at write time) and relevance (embeddings).
  Periodic "reflection" turns compress memories into higher-level beliefs.
- **Conversations**: two characters within range may talk; a conversation is one
  multi-turn exchange with both memories in context, bounded by a token budget.
- **Cost control**: shared town lore and character sheets sit in a cached prompt prefix;
  routine decisions use a small model, dramatic moments use a large one; token spend per
  simulated day is a first-class metric on the dashboard.
- **Determinism**: the sim is seeded; model calls are recorded to a run file and replayed
  from it, so a replay never calls the model.

## Planned stack

Go for the simulation core and server (goroutine per character, event log as source of
truth), a small web front end for the map and timeline, SQLite for memory streams,
embeddings for retrieval. Model access through one small interface so backends can swap.

## Milestones

- **v0** — 5 characters, no map, text-only day log. Memories and daily plans work.
- **v1** — map + movement + conversations; director events; run recording and replay.
- **v2** — reflections, relationships that change, a "story digest" written at day's end.
- **v3** — leave it running for a week; publish the best week as a replay.

## Open questions

- How much of a character's day can be scripted by a cheap planner without the town
  feeling robotic?
- What's the smallest memory model that still produces coherent grudges and friendships?
- Metric for "interesting": novelty of daily digests? number of cross-character callbacks?

## Status

v0 in progress on branch `feat/v0-core`: the core loop runs end to end with a scripted
(no-model) backend — plans, movement, memories with scored retrieval, conversations,
batched importance rating, record/replay. Ollama and Claude backends are next.

```sh
make build
./bin/smalltown run --days 1 --seed 3 --out runs/demo   # prints the day log
./bin/smalltown replay runs/demo                         # same log, zero model calls
make test
```
