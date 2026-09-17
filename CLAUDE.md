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

## Status / how to continue (updated 2026-09-17)
Branch `feat/v0-core` (not merged). Working end to end with the scripted fake:
`make build && ./bin/smalltown run --days 1 --seed 3 --out runs/demo` then `./bin/smalltown replay runs/demo`.

Next steps, in order (each a small commit):
1. `sim.follow`: when location *and* activity change in one tick, emit one Move event
   "goes to X and <activity>" instead of two lines (readability of the day log).
2. `internal/llm/ollama`: backend over `POST /api/chat` with `format` = the JSON schema,
   `stream:false`, `options.seed`; model per tier via flags (`--cheap-model`, `--smart-model`;
   local `qwen2.5:3b` is pulled). Test with `httptest`. Wire `--model ollama` in the CLI.
3. `internal/llm/claude`: Anthropic Go SDK (`github.com/anthropics/anthropic-sdk-go`),
   `client.Messages.New`, `System` = two text blocks with `CacheControl` on the Prefix block,
   structured output via `output_config.format` (JSON schema; objects need
   `additionalProperties:false`, no numeric bounds — schemas already comply), effort `low` for
   cheap tier. Default model `claude-opus-5` for smart, `claude-haiku-4-5` for cheap. Map
   `Usage` incl. cache read/write. Load the `claude-api` skill before writing it.
4. `internal/memory/sqlite`: persist streams (modernc.org/sqlite, no cgo) so runs can resume;
   `--out` dir gets `memory.db`.
5. Director events: `--event "1 09:00 The bakery's oven breaks down"` → `KindWorld` event
   perceived by everyone (perception already handles Location=="" world events).
6. End-of-day digest (smart tier) + reflections (v2 in README).
7. README: replace "Status: idea stage" with usage + what works; then open the PR for
   `feat/v0-core` (user merges PRs themselves) and register the project in HQ
   (`~/Projects/hq/projects.yaml`, `/hq` skill).
