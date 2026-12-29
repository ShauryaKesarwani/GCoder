# Architecture and delivery order

## Package boundaries (suggested, not a rigid file count)
Use one Go module (`go.mod`), target Go 1.25+ for rooted filesystem APIs; verify toolchain availability. `cmd/harness/main.go` wires config, provider, engine, tools, event sinks. Use `internal/` for packages:
- `agent`: loop, conversation, termination, repetition guard; no UI or Rust knowledge.
- `provider/deepseek`: HTTP request/response structs, API-specific extensions, error handling; provider interface only where useful for testing.
- `tools`: registry, schema definitions, file tools, search, todo; separate files by concern.
- `process`: shell detection, foreground/background lifecycle, platform-specific cleanup.
- `permissions`: allow/deny/ask decisions; shared by execution paths.
- `metrics`: usage aggregation and persistent budget ledger; keep accounting separate from UI.
- `session`: append-only JSONL, summary, request/response recording.
- `mcp`: minimal stdio Model Context Protocol client (JSON-RPC 2.0) that exposes
  external servers' tools as `mcp_<server>_<tool>`; `mcptest` provides a fake
  server for tests.

- `events`: typed events (model start/end, tool start/output/end, todo, usage, warning, completion).
- `config`: CLI/environment validation; `skills` and `ui` added later.
Use dependency injection for provider, tool registry, event sink and permission prompt where needed; avoid elaborate abstractions and cycles. UI consumes events; it must not own agent state. A plain renderer and interactive renderer share the same engine. A bounded event channel or callbacks are sufficient; do not block engine indefinitely on rendering.

## Delivery gates
1. Headless: configurable task/workspace, raw HTTP provider, append-only loop, required tools, safe limits, budget ledger, logs, plain progress; fake-server and unit tests first. A simple command/script takes a prompt and exits with meaningful status.
2. Validate: small paid smoke test only after checking balance/prices; run the autonomous Notes benchmark, preserve logs/artifacts. Independently verify generated app without fixing it by hand.
3. UI: connect Charm components to existing events; add optional skills, convenience commands, additional tools if not done. Never regress headless mode.
4. Polish: CI matrix, README, best successful run and one-page write-up. Repeat paid benchmark only if budget permits. Prefer one successful run over many unfinished features.

Suggested CLI (names adjustable): `harness run --workspace ./work --prompt-file task.md --thinking high --max-turns 80` and `harness chat --workspace ./work`. Support stdin/prompt input and cancellation. No interactive approvals in benchmark; explicit preauthorized policy, otherwise deny with a useful error. Nonzero exit on failure, budget/turn stop or failed configured verifier.

## Configuration
Environment overrides `.env` defaults; explicit CLI flags override non-secret settings. Provide `.env.example`, gitignore real `.env`, state and generated logs by default (explicitly export sanitized submission logs). Suggested keys: `DEEPSEEK_API_KEY`, `MODEL_BASE_URL`, `MODEL_NAME=deepseek-flash`, `THINKING`, `SEARCH_PROVIDER=deepseek`, `FIRECRAWL_API_KEY`, `BUDGET_USD=5`, `MAX_TURNS`, `COMMAND_TIMEOUT`, `MAX_TOOL_OUTPUT`, `CONTEXT_LIMIT`, `STATE_DIR`. Document optional npm/Git/Bash dependencies and provider-specific settings. Keep benchmark model fixed to assigned Flash. Prices and context limit must be verified from current provider docs, not guessed from older conversation claims. Never log secrets. Do not read unrelated environment files into model context.

## Deferred work
Session resume/replay, parallel independent tools, subagents, full OS sandbox, sophisticated loop detection and advanced UI. Compaction is now required; see the [Respan benchmark runbook](benchmark.md) for current settings and limits.
