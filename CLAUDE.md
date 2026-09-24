# smalltown

A small simulated town of LLM-driven characters with memories, daily routines and
relationships; stories emerge from the simulation instead of being scripted.

## Stack
- Language/runtime: Go 1.26 (standard toolchain)
- Package manager: go modules
- Tests: `go test ./...`
- Lint/format: `gofmt` + `go vet ./...` (`make lint`)

## Commands
| Task | Command |
|------|---------|
| Install deps | `go mod download` |
| Build | `make build` (→ `bin/smalltown`) |
| Run | `go run ./cmd/smalltown run --days 1` |
| Test | `make test` |
| Lint + format | `make lint` |

## Layout
- `cmd/smalltown/` — CLI (`run`, `replay`); backend selection in `newClient`.
- `internal/clock` — simulated minutes; `internal/event` — append-only event log (source of truth).
- `internal/town` — YAML town definition + validation; `towns/default.yaml` is Ashford Hollow (5 characters).
- `internal/embed` — `Embedder` interface; `Hash` = offline feature-hashing embedder (default).
- `internal/memory` — per-character memory stream; retrieval = recency × importance × relevance.
- `internal/llm` — `Client` interface, `Request` (cacheable `Prefix` + per-call `System` + optional JSON
  `Output` schema + `Tier` cheap/smart), schema builders, `Meter` (tokens per tier).
  `llm/fake` = schema-driven deterministic fake; `llm/record` = Recorder/Replayer (matched by request hash).
- `internal/agent` — a character's mind: `Prefix()` (shared cacheable system prefix), `PlanDay`,
  `Perceive`/`Decide`, `Converse`, `Flush` (batched importance rating), `NewScripted` (rule-based fake
  used by `--model fake`).
- `internal/sim` — the tick loop (wake/plan → follow plan → perceive/decide/act → flush), seeded order.
- `internal/daylog` — text renderer for the event log.

## Conventions
- See global preferences in `~/.claude/CLAUDE.md` (conventional commits, feature branches, etc.).
- Run tests and lint before declaring work done.
- The event log is the source of truth; renderers and replays read from it.
- Every model call goes through the `llm.Client` interface so backends (fake, Ollama,
  Claude, record/replay) stay swappable and runs stay reproducible.

## Gotchas / decisions
- Scaffolded into an existing repo (README brief predates the code), so the README keeps
  its pitch/architecture sections.
- Only relevance is min-max normalised in retrieval; recency/importance already sit on 0–1.
  Normalising recency too let a two-hour gap drown a strong topical match on small streams.
- Decide is only called when perception changed (new arrival or event) — this is the main
  cost control. Talk has a 3-hour per-pair cooldown (`agent.TalkCooldown`).
- Fake output is seeded from run seed + request hash, so runs are byte-for-byte reproducible;
  `TestRunIsDeterministicAndReplays` guards this.
- `go build ./...` writes a `smalltown` binary into the repo root (single main package); it is
  gitignored — use `make build` (→ `bin/`).
- pre-commit: the dnephin `go-vet` hook fails on the repo root, so `go vet ./...` is a local hook.

## Status / how to continue (updated 2026-09-24)
Branch `feat/v0-core` (not merged, pushed). Working end to end:

```sh
make build
./bin/smalltown run --days 1 --seed 3 --out runs/demo            # scripted, no model
./bin/smalltown run --model ollama --days 1 --tick 60 --out runs/o # local qwen2.5:3b
./bin/smalltown run --days 3 --resume runs/demo                   # replay, then continue live
./bin/smalltown replay runs/demo                                  # zero model calls
./bin/smalltown run --seed 3 --event "1 12:00 @bridge A barge runs aground."
make test
```

Done: clock, event log, town YAML, embeddings, memory + retrieval, llm interface/meter/schemas,
fake + scripted + ollama + claude backends, record/replay/resume, agent (plan, perceive, decide,
converse, batch importance), sim loop, director events, day log, CLI, memories.jsonl export.

**Open bug (next thing to fix):** `replay` of a run produced by `--resume` diverges
(`ErrDiverged` at ~call 20 of day 1) even though a plain `run`→`replay` round-trip is clean and
`TestRunIsDeterministicAndReplays` passes. Reproduce:
`./bin/smalltown run --seed 3 --days 1 --out runs/r && ./bin/smalltown run --seed 3 --days 3 --resume runs/r && ./bin/smalltown replay runs/r --days 3`.
First thing to check: run the same 3-day sim twice with `--out a` / `--out b` and diff the call
hash sequences (`jq -r .hash`) — establishes whether a 3-day run is deterministic at all, or
whether the duplicate-hash queues in `record.Replayer` are served in a different order when the
recording was written across two processes. 38 of 150 entries share a hash with another entry,
which is legitimate (identical prompts recur), so ordering within a hash queue is the suspect.

Remaining v0 steps, in order (each a small commit):
1. Fix the resume-then-replay divergence above.
2. `internal/memory/sqlite`: persist streams (modernc.org/sqlite, no cgo) so a resumed run keeps
   its memories instead of rebuilding them from replayed calls; `--out` dir gets `memory.db`.
3. End-of-day digest (smart tier) written as a `KindDigest` event + reflections (README v2).
4. Live smoke test of the Claude backend once credentials exist on this machine
   (`ANTHROPIC_API_KEY` is unset and the `ant` CLI is not installed here); check
   `cache_read_input_tokens` is non-zero from the second call on.
5. README: usage section from the commands above; then open the PR for `feat/v0-core`
   (the user merges PRs themselves) and register the project in HQ (`~/Projects/hq/projects.yaml`).
