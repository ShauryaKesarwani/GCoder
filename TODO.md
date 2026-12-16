# GCoder progress

`[x]` verified · `[~]` in progress · `[ ]` pending. Deadline: **22 Dec 2026, EOD IST**.

**Next:** prepare stage 6's task and verifier. Verify official DeepSeek search
when authorized. Stages 10–11 do not block the Linux submission.
See [assignment](docs/assignment.md) and [acceptance criteria](docs/benchmark.md).

## Stage 1 — Provider, agent loop and accounting
- [x] Compare OpenAI Go SDK and raw HTTP using a local fake DeepSeek server.
- [x] Verify both clients through a two-turn mocked file-read loop.
- [x] Typed Flash provider, cancellation and failure handling.
- [x] Append-only loop, ordered tool batches, limits and repetition guard.
- [x] Rooted read/write/edit and tool validation.
- [x] CLI, plain progress and fake-server end-to-end test.
- [x] Configurable OpenAI-compatible base URL and model ID; verified multi-turn HTTPS mock and OpenAI cached token usage.
- [x] Persistent budget reservations and cache metrics.
- [x] Private logs and summaries.
- [x] Simplify the agent loop and explain the HTTP types, system prompt and tool dispatch.
- [x] One FreeInference `deepseek-v4-flash` smoke request via Go provider: valid read call, SDK decoded same response locally. This was not an official benchmark run.

## Stage 2 — Workspace and CLI
- [x] Read root `AGENTS.md` once at startup with rooted, bounded access and a stable session prefix.
- [x] Select projects via `run PATH`, `--workspace` or `WORKSPACE`, and trusted settings via `--env-file` or `GCODER_ENV_FILE`; tested from outside the project.
- [x] Default to 60 model calls per prompt, reset on follow-up, preserve cumulative spending, context, history and counters. Verify small windows and call-limit recovery.
- [x] Number chat turns; add `/help`, `/session`, `/skills`, `/todos`, `/exit`. Verify private transcript, usage, todo snapshots and summaries on Linux.
- [x] Add [progression log](docs/progression.md), photo guide, feature highlights and expanded usage examples.
- [x] Default to a rooted `./work` directory and keep `--workspace` available.
- [x] Plain `./harness run` conversation: follow-ups, visible replies and tools, Ctrl+C/EOF, one summary.
- [x] Verify rebuilt CLI on Linux with a local mock: terminal, cancellation during a request, `--prompt`, `--prompt-file` and multiline piped stdin.
- [x] Live FreeInference smoke test: project rules, on-demand skill, native navigation, todo updates, local commands, follow-up and private logs. [Run details](docs/progression.md).
- [x] Update README and `docs/personal_docs/code-map.md` with current commands and the two loops.

## Stage 3 — Foreground shell and permissions
- [x] Foreground Bash: Linux runtime tested, macOS cross-built. Timeout, cancellation, filtered environment and bounded live output.
- [x] Read-only allowlist, interactive y/N, explicit denials and exact headless preapproval.
- [x] Add shell and runtime discovery to the initial prompt and a mocked tool-loop check.
- [x] Windows: Git Bash first, PowerShell fallback, Job Object cleanup. Cross-compiled Windows amd64 binary and process tests; Windows vet passed.
- [x] Linux terminal smoke test: fake model, automatic `pwd`, approved Python execution, live output, ordered tool results and Ctrl+C.

## Stage 4 — Managed background servers

- [x] Extend `bash` with `operation: start | status | stop` and `process_id`; keep `run` the default. Reuse foreground permissions, workspace and environment filtering.
- [x] Track jobs per session with harness IDs, liveness, exit status and bounded stdout/stderr. Limit to four active jobs and 16 records. Use timed commands by default; `start` alone accepts `timeout: 0` until stop or session exit.
- [x] Stop child trees on explicit stop, Ctrl+C, normal exit, errors and budget/turn stops. Handle unknown IDs, early exit and repeated stop.
- [x] Linux: real local HTTP server → readiness → curl → logs → stop. CLI smoke check with a fake model and Python server verified port reuse after stop, Ctrl+C and HTTP 503. Cross-built macOS and Windows; native checks still pending.

## Stage 5 — Required web search and safe billing

- [x] Document the [DeepSeek protocol and cost blocker](docs/personal_docs/search.md). Native `max_tokens` applies per inference step, not per whole request.
- [x] Live FreeInference check: `deepseek-v4-flash` supports ordinary function calls but rejected `deepseek_web_search` with HTTP 400 (missing `function`).
- [x] Implement `web_search` and `web_fetch` with explicit Firecrawl / standalone DeepSeek / off selection. No automatic fallback or native multi-step requests.
- [x] Check Firecrawl credit availability and reserve standalone DeepSeek charges in the persistent ledger. Test input rejection, key isolation, switching and budget refusal.
- [x] Verify live FreeInference + Firecrawl search and fetch, citations, stable prefix and sanitized logs. Three Firecrawl credits used.
- [x] Resolve DeepSeek search key overrides and fallback, reject missing credentials at startup and document PowerShell setup.
- [ ] Verify direct DeepSeek Search/Fetch with authorized credentials and reconcile actual charges.

## Stage 6 — Benchmark preparation and offline rehearsal

- [ ] Clarify outstanding rules with the team: cumulative credits, permitted setup/generators, authentication and evaluation conditions. Assume $5 cumulative until confirmed.
- [ ] Write a standalone task prompt and repeatable launch command outside the engine. Check Linux prerequisites: Rust/Cargo, Loco CLI, SQLite build dependencies, curl and Git.
- [ ] Define a narrow headless policy for project generation, builds, tests, server startup and localhost CRUD checks. Test dynamic IDs/ports against current command rules; no mid-run prompts.
- [ ] Build an independent verifier outside the generated project. Run tests, wait for readiness with a timeout, check persisted CRUD values and deletion, capture evidence and always stop the server.
- [ ] After stages 4–5, rehearse with a fake model and disposable workspace: failing test → edit → passing test → live HTTP check → cleanup. Check nonzero failure exits and sanitized artifacts.

## Stage 7 — Official Flash smoke test and cache checks

- [ ] Obtain the team's direct credentials and explicit authorization. Verify balance, current prices, context, search bounds and remaining ledger allowance before spending.
- [ ] Pin `https://api.deepseek.com`, `deepseek-flash`, effort and search provider. Verify the real spending guard is active; custom endpoint mode does not enforce the Flash cap.
- [ ] Run one small authorized tool loop. Verify reasoning replay, search, tool IDs, actual usage fields, per-call latency and cost against the ledger.
- [ ] Check weighted cache rate `sum(hit) / (sum(hit) + sum(miss))`. Investigate changed prefixes, missing counters and oversized tool output. No padding or artificial warming.

## Stage 8 — Autonomous Rust/Loco Notes benchmark

- [ ] Start in a fresh workspace. Record versions, initial dependencies, cache conditions, limits, provider settings and starting balance.
- [ ] Have GCoder run `loco new` with the REST template, create `notes` (`id`, `title`, `body`, `created_at`) and implement POST/list/get/PUT/DELETE under `/api/notes`.
- [ ] Have the agent write tests for every endpoint and run `cargo test`, fixing failures itself. No manual edits to the generated project.
- [ ] Have the agent start the server, verify all five endpoints with real curl requests, capture results and stop it.
- [ ] Independently verify the generated project and preserve evidence. If it fails, record the failure; only authorize another attempt within remaining credit.

## Stage 9 — Submission

- [ ] Select the best **successful** run and preserve its generated Rust project, task prompt, execution settings, test output and HTTP evidence.
- [ ] Export reviewed, sanitized raw usage logs and summary: cache hits/misses and rate, input/output tokens, turns, elapsed time, USD cost and verification outcome. Reconcile cumulative spend.
- [ ] Finish README build/run instructions, design decisions, search provider, guardrail limitations and actual platform test results. Check a clean checkout for reproducibility and secrets.
- [ ] Write one page on measured cache improvements, failures and next steps. Check all four [deliverables](docs/assignment.md) before submission.

## Stage 10 — Parallel improvements, time permitting

- [x] Native `grep`, `find`, `ls`, `stat`: rooted paths, deterministic order, bounded output, exclusions, regex/glob docs and symlink tests.
- [x] Structured todo tool: per-prompt seed, stable IDs, atomic updates, progress events and summary counts. A completed todo is not proof of verification.
- [ ] GitHub Actions build/test matrix for Linux, macOS and Windows. Run native macOS and Windows shell tests including cancellation, Git Bash selection and PowerShell fallback.
- [ ] Improve progress callbacks and display per-call usage, cache, time and verification results; keep terminal output out of model history.

## Stage 11 — After the benchmark

- [ ] Options tool: let the harness present choices and collect the user's decision.
- [ ] At new-session/project setup, ask whether the harness should make decisions on the user's behalf or keep the user involved. Honor that preference without bypassing permissions or budget limits.
- [ ] Conservative persistent user memory, inspired by Hermes: retain useful preferences across sessions through small, evidence-backed updates, not aggressive inferences or sudden changes. Let the user inspect, correct and forget stored preferences; never store secrets.
- [ ] Harness-specific metrics tool: let the user ask the agent to check and report actual session metrics (tokens, cache hit rate, calls/turns, tools, time and cost). Read authoritative harness counters, distinguish unknown/estimated values, and never invent metrics.
- [x] Project and global `.agents/skills/` discovery, project precedence and standalone `SKILLS.md`. Stable, source-labelled project instructions and metadata-only catalog.
- [x] Parse `SKILL.md` name/description; `load_skill` reads bodies and rooted package references on demand. Skills do not grant permissions.
- [ ] Consider bundled and explicitly configured extra skill roots, nested instruction scopes and append-only discovery of later instructions.
- [ ] Consider bundled browser, Firecrawl and Rust/Loco skills. Keep browser/search execution in real tool implementations; skills explain how to use them and must not bypass provider selection, permissions or budget checks.
- [ ] Rich terminal UI. Design explicit session resume using validated history and tool-call groups; redacted logs alone are not exact provider state.
- [ ] When implementing compaction, place a compacted summary block immediately after the system prompt. Preserve necessary decisions, progress and unresolved work; strip or remove older tool outputs according to relevance. Keep retained tool-call/result groups protocol-valid, retain original history in private logs, and measure/document the cache-prefix reset caused by compaction.
- [ ] Revisit runtime subagents, parallel tool execution and stronger sandboxing separately. Keep the benchmark loop sequential.

## Suggested parallel development split

These are independent **development** assignments, not subagents inside GCoder.
Use separate branches/worktrees and mock APIs. One integrator owns shared files.

| Owner | Start now | Scope |
| --- | --- | --- |
| A — processes | Stage 10 | Native macOS/Windows lifecycle tests for `internal/process/` |
| B — search | Stage 5 | `internal/provider/deepseek/`, `internal/metrics/`, search fixtures and cost-bound findings |
| C — validation | Stage 6 | External prompt, preflight, verifier and local server fixtures; agree on policy needs with integrator |
| D — optional | Stage 10 | Cross-platform CI workflows |
| Integrator | Throughout | CLI/config, agent loop, tool schemas/dispatch, permissions, README and this checklist |

Before merging, agree on the tool/usage interfaces. Each owner runs focused
tests; the integrator runs `go test -race ./...`, `go vet ./...`, builds the
CLI and performs the combined rehearsal. Keep paid runs with one operator.
