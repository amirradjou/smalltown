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
- `cmd/smalltown/` — CLI entry point (`run`, `replay`)
- `internal/` — simulation core, one package per concern (clock, event log, town
  definition, memory, model backends, agents, sim loop)
- `towns/` — town definitions (YAML): lore, locations, characters

## Conventions
- See global preferences in `~/.claude/CLAUDE.md` (conventional commits, feature branches, etc.).
- Run tests and lint before declaring work done.
- The event log is the source of truth; renderers and replays read from it.
- Every model call goes through the `llm.Client` interface so backends (fake, Ollama,
  Claude, record/replay) stay swappable and runs stay reproducible.

## Gotchas / decisions
- Scaffolded into an existing repo (README brief predates the code), so the README keeps
  its pitch/architecture sections and the scaffold's "Getting started" was merged in.
