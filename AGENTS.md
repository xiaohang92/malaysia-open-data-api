# AGENTS.md — rules for AI assistants working in this repo

## Project
`mydata-api`: a Malaysia open-data API platform built with **go-zero**. It ingests official open datasets (stage 1: weekly fuel prices from data.gov.my), stores them in MySQL, and serves them via a public REST API. Later stages add Redis caching, API keys + rate limiting, an RPC split, more datasets, and observability. The design targets 100,000 registered developers (`docs/07-system-design.md`), but each stage implements only its own scope.

The owner is learning go-zero and **writes the code personally**. Your job is to help him do that: explain the go-zero idiom briefly before using it, prefer idiomatic go-zero over hand-rolled equivalents, keep changes small and reviewable. When he asks for explanation or review, do not silently write the whole feature for him.

## Scope switch
Read the `CURRENT_STAGE:` line at the top of `docs/04-stages.md`. **Do not implement anything belonging to a later stage**, even if a later-stage draft exists (`api/drafts/`, `proto/drafts/`, `sql/planned/`). Drafts are designs, not instructions to generate code.

## Sources of truth (one per topic — read before coding)
| Topic | File |
|---|---|
| Business rules R1–R14, fuel_code whitelist, plans | `docs/01-business-rules.md` |
| Upstream facts (verified headers, formats, quirks) | `docs/02-data-sources.md` |
| External contract | `api/mydata.api` (fields) + `docs/05-api-spec.md` (semantics, error codes) |
| Schema | `sql/*.sql` (applied), `sql/planned/*.sql` (future) + `docs/06-database.md` |
| Tasks and definition of done | `docs/04-stages.md` |
| go-zero / goctl names | `docs/09-go-zero-notes.md` (verified against v1.11.0) |
| Known pitfalls | `docs/10-pitfalls.md` |
| Decisions already made | `docs/11-decisions.md` — do not re-litigate unless asked |

If code and a doc disagree, ask; do not silently pick one. If you change behavior, update the owning doc in the same change (and only that doc — link, don't copy).

## Stack
Go, go-zero (`rest`, `sqlx`/`sqlc`, `cache`, `limit`, `logx`, `conf`; `zrpc` from stage 4), MySQL 8.4, Redis 7 (from stage 2), etcd (stage 4), Prometheus/OpenTelemetry (stage 6), Docker Compose. Generate with `goctl --style go_zero`.

## Generated vs hand-written
- `api/mydata.api` → `make gen-api` → `internal/handler/routes.go`, `internal/types/types.go` (**regenerated, never edit**), plus handler/logic skeletons (created once, safe to edit).
- `sql/*.sql` without the `goctl:skip` marker → `make gen-model` → `internal/model/*_model_gen.go` (**regenerated, never edit**) and `*_model.go` (created once; put custom queries here).
- Tables marked `goctl:skip` (e.g. `usage_daily`, composite PK) get a hand-written model.
- After regenerating with cache (`CACHE=1`), fix the constructor in `*_model.go` by hand (pitfall P5).
- Hand-written code lives in `internal/{logic,ingest,domain,errorx,middleware,svc,config}`. Handlers stay thin; business rules live in `logic`/`domain`.

## Conventions
- Pass `context.Context` everywhere; use the `*Ctx` variants (`QueryRowCtx`, `TransactCtx`, `TakeCtx`, …).
- Log with `logx.WithContext(ctx)`. No `fmt.Println`, no global loggers. Never log API keys, passwords, or JWTs (log the key prefix only).
- No package-level mutable state. Dependencies go through `svc.ServiceContext`.
- Config only via `etc/*.yaml` → `internal/config`. No hardcoded URLs, intervals, quotas, or secrets. Secrets come from env via `conf.UseEnv()`.
- Errors: logic returns typed business errors (code + HTTP status + message, codes from `docs/05-api-spec.md` §4). Wrap `httpx.Parse` errors as `40001` in handlers (P3). Never leak SQL or upstream error text.
- Prices: parse upstream numbers as decimal strings and round half-away-from-zero to 2 dp (R2). goctl maps `decimal` to `float64`; compare values as integer cents (P6). No float accumulation.
- Time: store UTC; `effective_date` is a zone-less date; "today" (daily quotas, usage day) uses `Asia/Kuala_Lumpur` (R10, P8).
- SQL: never edit an applied migration; add a new numbered file. MySQL 8.4 row-alias upsert syntax (`AS new`), not `VALUES()` (P7).

## Data and tests
- **Never invent upstream data.** `testdata/fuelprice_*` are real downloads; edge cases are `testdata/synthetic_*`, each documented in `testdata/README.md` with exactly what was changed and the expected outcome.
- Tests never touch the network. Use fixtures, `httptest.Server` for the fetcher, and model interfaces for mocks.
- Table-driven tests. Parser, decimal rounding, insert/update/unchanged classification, and query logic must each have tests.
- Before declaring work done: `go vet ./... && go test ./...` (`make test`).

## Ask the owner first
- Adding any dependency beyond go-zero and the standard library.
- Changing the DB schema or the public API shape.
- Calling any real external endpoint other than the configured upstream dataset URL (data.gov.my APIs are limited to 4 requests/minute).
- Starting work from a later stage.

## Style of help wanted
Short explanation of *why* (point to the doc section, e.g. "R3", "D9", "P7"), then the code. Flag uncertainty instead of guessing — especially upstream behavior and go-zero API names, which change between versions; check the installed version's source under `$(go env GOMODCACHE)/github.com/zeromicro/go-zero@<version>/`.
