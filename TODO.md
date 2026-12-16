# GCoder progress

`[x]` verified · `[~]` in progress · `[ ]` pending. Deadline: **22 Dec 2026, EOD IST**.

**Next:** verify browser interaction from the Windows practice run or retest,
resolve missing Loco with approval, then check balance and authorize the cold
Respan run. [Interviewer feature sheet](docs/features.md).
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
- [x] Simplify the interviewer README with UI-first project commands and Linux/macOS/Windows build/install instructions. Automatically select launch `.env`, then `~/.gcoder/.env` (legacy `harness.env` fallback); test precedence and prevent target-workspace config loading.
- [x] Read root `AGENTS.md` once at startup with rooted, bounded access and a stable session prefix.
- [x] Select projects via `run PATH`, `--workspace` or `WORKSPACE`, and trusted settings via `--env-file` or `GCODER_ENV_FILE`; tested from outside the project.
- [x] Default to 60 calls per chat prompt and 150 for one-shot and benchmark tasks. Preserve cumulative spending, context, history and counters.
- [x] Windows log follow-up: pipeline failures, inspection guard across compaction, job list and HTTP wait, expanded project authorizations and shell decision counters.
- [x] Preserve source declarations during redaction, improve argument errors, count reasoning and provider cost, cache web fetches and expose adjustable quotas.
- [ ] Retest these changes in a live one-shot run and native Windows session.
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
- [x] Routine project commands, compound Bash checks, loopback curl, actionable denials and `--strict-shell`. Replayed Windows curl/log command on Linux.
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
- [x] Implement `web_search` and `web_fetch` via Firecrawl, standalone DeepSeek or keyless Bing RSS / Jina Reader. Test `auto` startup selection and live keyless tools.
- [x] Check Firecrawl credit availability and reserve standalone DeepSeek charges in the persistent ledger. Test input rejection, key isolation, switching and budget refusal.
- [x] Verify live FreeInference + Firecrawl search and fetch, citations, stable prefix and sanitized logs. Three Firecrawl credits used.
- [x] Resolve DeepSeek search key overrides and fallback, reject missing credentials at startup and document PowerShell setup.
- [ ] Verify direct DeepSeek Search/Fetch with authorized credentials and reconcile actual charges.

## Stage 6 — Benchmark preparation and offline rehearsal

- [ ] Final Linux readiness gate (checked 2026-12-16): harness tests/race/vet/build and strict/default offline rehearsals pass; preflight fails because Loco is missing. Install Loco only with approval, confirm CLI flags and SQLite/build dependencies, rehearse real generation, run the independent verifier and browser CRUD checks, then confirm Respan balance/rate bounds and authorize the fresh cold run. No paid benchmark was started during this check.

- [x] Record interviewer clarification: $5 final Respan run, cold cache, required compaction, minimal frontend, one-shot sufficient.
- [~] [Standalone task](benchmark/task.md), launch and preflight. Rust/Cargo, Git and curl available. Loco missing; check SQLite dependencies.
- [x] Rehearse exact shell permissions, fixed port and returned note IDs with no mid-run prompts.
- [~] External verifier checks CRUD, HTML, tests and server lifecycle. Exercise independent mode against real Loco and check the frontend in a browser.
- [x] Linux offline rehearsal: scripted failure → edit → passing retry → real curl against fixture → cleanup.
- [x] One-shot rehearsal passed with strict approvals and with default project rules (only the custom verifier preapproved).
- [~] Windows practice run: user reports scaffold, 36 passing tests, HTTP CRUD and SQLite verification. Browser interaction and independent verification pending.
- [x] Local compaction with deterministic checkpoints, preserved tool groups, transcript and logged cache boundaries.
- [x] Hybrid compaction and `/compact` in both terminals. Mock-test metered summary, local fallback, latest-call reserve and continuation.
- [x] Pi-inspired adaptive summary allowance, larger digest, reserve-based trigger, focused `/compact` and long-summary retention.
- [~] [Native Windows prompts](docs/windows-test.md): Git Bash, resume and interactive questions confirmed. Recheck x64 Rust linking, controls, compaction and cleanup.
- [x] Add Windows x64 MSVC and SDK discovery and preserve build environment; fixture-test VS 2022 Community layout and x86 mismatch.
- [x] User verified Windows x64 Cargo build and execution with Visual Studio 2022 Community and MSVC link.exe.
- [x] Linux/macOS Cargo, Homebrew and SDK path handling. Linux ARM64 real offline Cargo build via mock model with `/usr/bin:/bin` launch PATH. macOS amd64/arm64 cross-built; native test pending.
- [x] Prompt history, chat-only `/revert [n]`, agent label color, context percentage and scrolling during decisions.
- [x] Full-screen composer grows from 3 to 7 rows with borders. Single prompt, Shift+Enter, Ctrl+↑/↓ and idle Tab thinking changes.
- [x] Cap long tool previews, retain session-private output references and recover evidence after compaction. Test ID paging, search, cleanup and mixed question batches.
- [x] Offline fresh-machine fixture: missing folder confirmation, absent Git/Rust/Loco on PATH, approved simulated setup, verification and large-output recovery.
- [ ] Test real prerequisite setup with explicit user consent on a clean machine.

## Stage 7 — Respan Flash smoke test and cache checks

- [~] Respan smoke authorized, observed pricing reconciled against peak ledger; verify actual credit balance before final run.
- [x] Mock both Respan endpoints, verify bearer auth, model routing, ledger, native-only cache accounting and missing-counter stop.
- [x] Run authorized [Respan smoke checks](docs/benchmark.md#gateway-smoke-check--16-december-2026): reasoning replay, thinking modes, search, tool IDs, native usage, latency, costs.
- [x] Verify weighted cache rate `sum(hit) / (sum(hit) + sum(miss))` on the two-call GCoder session. Measure the cold coding run separately.

## Stage 8 — Autonomous Rust/Loco Notes benchmark

- [ ] Start in a fresh workspace. Record versions, initial dependencies, cache conditions, limits, provider settings and starting balance.
- [ ] Have GCoder run `loco new` with the REST template, create `notes` (`id`, `title`, `body`, `created_at`) and implement POST/list/get/PUT/DELETE under `/api/notes`.
- [ ] Generate and verify a minimal browser UI for listing, creating, editing and deleting notes.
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

- [ ] Clean up provider naming and boundaries: move shared Chat Completions message/tool/request/response types out of `provider/deepseek` into a neutral package, and name the generic HTTP client for its OpenAI-compatible protocol. Keep DeepSeek-specific thinking settings and pricing separate. Preserve serialization, reasoning/tool replay and existing compatible endpoint behavior with regression tests.

- [x] Interactive `question` tool with recommendation and delegation. Select `--decisions ask|auto` at launch; permissions remain separate.
- [ ] Conservative persistent user memory, inspired by Hermes: retain useful preferences across sessions through small, evidence-backed updates, not aggressive inferences or sudden changes. Let the user inspect, correct and forget stored preferences; never store secrets.
- [ ] Harness-specific metrics tool: let the user ask the agent to check and report actual session metrics (tokens, cache hit rate, calls/turns, tools, time and cost). Read authoritative harness counters, distinguish unknown/estimated values, and never invent metrics.
- [x] Project and global `.agents/skills/` discovery, project precedence and standalone `SKILLS.md`. Stable, source-labelled project instructions and metadata-only catalog.
- [x] Parse `SKILL.md` name/description; `load_skill` reads bodies and rooted package references on demand. Skills do not grant permissions.
- [ ] Consider bundled and explicitly configured extra skill roots, nested instruction scopes and append-only discovery of later instructions.
- [ ] Consider bundled browser, Firecrawl and Rust/Loco skills. Keep browser/search execution in real tool implementations; skills explain how to use them and must not bypass provider selection, permissions or budget checks.
- [x] Opt-in `--ui` with Markdown, scrolling, multiline composer, muted tools, decisions and usage footer. Linux terminal checked.
- [x] Cancel individual UI turns and import prior workspace excerpts with `/resume`. Test interrupted tool batches and ask-mode decision reminders.
- [~] Native Windows console input for Shift+Enter and multi-line paste. Retest in Windows Terminal.
- [ ] `@` picker, `/` suggestions, configurable shortcuts and exact session replay.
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
