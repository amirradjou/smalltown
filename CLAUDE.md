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
- README is short (~600 words, picture first); details go to `docs/GUIDE.md`.
- `run.json` in a run dir holds seed/tick/lines/events/model; replay and resume take unset
  flags from it and refuse contradicting ones. The Resumer wraps the Recorder (not the
  other way round) so replayed calls are not appended twice.
- sqlite memory persistence was dropped from v0: resume rebuilds all state (not only
  memories) by replaying calls, and `memories.jsonl` already exports the streams.
- Only relevance is min-max normalised in retrieval; recency/importance already sit on 0–1.
  Normalising recency too let a two-hour gap drown a strong topical match on small streams.
- Decide is only called when perception changed (new arrival or event) — this is the main
  cost control. Talk has a 3-hour per-pair cooldown (`agent.TalkCooldown`).
- Fake output is seeded from run seed + request hash, so runs are byte-for-byte reproducible;
  `TestRunIsDeterministicAndReplays` guards this.
- `go build ./...` writes a `smalltown` binary into the repo root (single main package); it is
  gitignored — use `make build` (→ `bin/`).
- pre-commit: the dnephin `go-vet` hook fails on the repo root, so `go vet ./...` is a local hook.

## Status / how to continue (updated 2026-11-17)
v0 is complete on `feat/v0-core` (PR open, not merged): scripted/ollama/claude backends,
record/replay/resume (resume-then-replay bug fixed, see `TestResumedRunReplaysLikeAFullRun`),
director events, end-of-day digest, day log, `tools/timeline` + `make picture` for the README
image, MIT licence.

Left: a live smoke test of `--model claude` (needs a key; check `cache_read_input_tokens`
is non-zero from the second call), a recorded local-model run worth showing (qwen2.5:3b on
this CPU is minutes per call under load), then the v2 items in docs/GUIDE.md "Not built yet".
