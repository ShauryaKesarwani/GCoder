# Assignment and acceptance criteria

Deadline Tuesday 22 December 2026 EOD IST. The [original assignment](assignment.md)
plus the interviewer's follow-up require a **fresh cold run**, **$5 Respan credit
for the final run**, minimal development spend, context compaction and a minimal
browser frontend. One-shot is sufficient; equivalent Pi tool capabilities are
accepted. No manual edits to generated code.

## Linux runbook

1. Build `go build -o harness ./cmd/harness`. Run `benchmark/run.sh` without
   arguments for preflight. Check Rust, Git, curl, Python 3.10+, SQLite build
   dependencies and a free port 5150. The command list targets Loco CLI 1.4.0;
   confirm `loco new --help` locally. The REST wizard maps to database enabled,
   `--bg async --assets none`. No UI framework is required.
2. `python3 benchmark/rehearse.py` uses a mock model, fake generator and test
   commands, a real local HTTP fixture and curl. It checks failure → edit →
   retry → server → CRUD → cleanup. It does not test Rust or spend credits.
3. Before spending, confirm balance, rate bounds, actual context and usage with
   a separately authorized small smoke request, using a different prompt.
   Export `RESPAN_API_KEY` privately. The primary endpoint is
   `https://gateway.respan.ai/v1/chat/completions`, model `deepseek/deepseek-flash`.
   If native counters are absent, stop and test the separate pass-through
   `https://api.respan.ai/api/deepseek/v1/chat/completions` with `deepseek-flash`.
   No automatic paid retries. The pass-through model spelling needs live confirmation.
4. After approval, use `benchmark/run.sh --live` or `--live-pass-through` for
   the verified route. The launcher ignores `.env`, uses [keyless web tools](personal_docs/search.md), creates
   an empty directory and passes [only these exact commands](../benchmark/commands.txt).
   Record initial tool versions, global skills, Cargo cache and spend. Do not
   warm the prompt. The persistent Respan ledger includes earlier smoke charges,
   so its effective allowance can be lower than $5. Never clear it to retry.
5. Save the printed workspace and private session path. Independently run
   `benchmark/gcoder-check --project /path/to/workspace/notes` with Cargo on
   PATH. Save stdout, stderr and exit status. Open `/` on a running server and
   check create, refresh, edit and delete in a browser separately.

## Scoring

For every call preserve `usage.jsonl` with endpoint, request ID, raw usage,
timing, compaction count and estimated cost. Require native nonnegative
`prompt_cache_hit_tokens` and `prompt_cache_miss_tokens` that sum to
`prompt_tokens`. Report `sum(hit)/(sum(hit)+sum(miss))`, not a mean of rates.
Missing counters invalidate the score; OpenAI cached-token inference is only
for other providers. Report actual USD from Respan logs alongside local
estimates, total calls, input/output tokens, wall time and success evidence.

## Gateway smoke check — 16 December 2026

`deepseek/deepseek-flash` resolved to `deepseek/deepseek-v4.1-flash-1214`.
Auto, disabled, low, high and max requests succeeded. A tool call with
reasoning replay returned the expected value. A separate two-call GCoder
session ran Bing RSS search and Jina Reader fetch: 0/2,694 then 2,688/3,767
input tokens hit cache (41.60% weighted), 106 output tokens. Respan logged
$0.000637614 for this session. All ten successful smoke calls together cost
$0.002143545 in Respan logs; peak-rate ledger estimate $0.004287090.
Observed per million tokens: $0.003 hit, $0.15 miss, $0.60 output. Check
balance separately. These probes are not the cold coding benchmark.

## Compaction

Following [Pi's compaction approach](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/compaction.md),
GCoder reserves 16,384 tokens, capped at 15% of the window for small models.
The trigger is the larger of estimated and last reported usage reaching
`context_limit - reserve` (983,616 on Flash's 1M window). The byte-based
estimate is conservative, so reported usage may be lower. GCoder builds a local
checkpoint immediately after the frozen system message. It retains user
instructions and question answers. It walks backwards through the active
prompt, keeping whole exchanges up to a byte budget of `min(80000, context
limit / 5)` and always keeping the latest batch. Older tool results become
references; a mixed batch with a question retains all IDs but replaces stale
sibling results with notes. The checkpoint summarizes up to 12 recent actions
and the current todo state. `/compact` also makes the most recently completed
turn eligible. `/compact keep SQLite decisions and failing tests` supplies
optional summary focus (first 2,000 characters). It does not add a user
message or reset the prompt allowance.

If the local checkpoint saves space, GCoder can spend **one** call to the
configured model on a separate, tool-free digest. It uses short excerpts,
action notes, previous summary and todo state, not the full transcript or
archived outputs. The digest includes up to 64 KiB of older exchanges plus
the previous summary and checkpoint. The output allowance scales with
reclaimable bytes (roughly four per token, 512 token target minimum),
capped at 8,192 tokens and one eighth of the context. Timeout: two minutes.
The summary is accepted whole or discarded, never cut at a character limit.
The generated summary supplements the local evidence only if it fits and
still saves space. An unavailable model, invalid answer, tool request,
timeout or insufficient call allowance leaves the local checkpoint in use.
Automatic compaction reserves the last prompt call for the task. Cancellation,
accounting and logging failures still stop the run.

`usage.jsonl` marks these calls with `purpose: compaction`. Include their
usage and cost in the benchmark. A failed transport retains the full cost
reservation and makes the aggregate cache rate unknown. `session.jsonl`
identifies the applied checkpoint as `model` or `local`.
The original sanitized transcript remains append-only. A checkpoint requires
more than 512 bytes of savings automatically, or any savings when requested
manually. Oversized retained content can still stop a run.

The changed prefix can cost cache hits on the next call. `session.jsonl`
records the boundary and byte counts; compare native usage immediately before
and after, including **every** call in the score. If none occurred, say so.

Before compaction, long results already use [bounded previews](../README.md#large-tool-results).
Reducing replay bytes and improving hit rate are different objectives: fewer
replayed tokens can lower cost even when the percentage of hits falls.

## Agent task (pass as user prompt, not hardcoded in engine)
See [task.md](../benchmark/task.md). SQLite, numeric IDs, same-origin HTML,
JSON response shapes, local unauthenticated notes and port 5150 are practical
implementation choices for repeatable checks, not extra interviewer requirements.

## Verification
Agent must run tests and live HTTP checks itself; external verifier is additional evidence only. Provide optional independent command/script outside generated project that runs cargo tests, starts server, waits for readiness with timeout, exercises create/list/get/update/delete and verifies persisted fields and deletion, then stops server even on failure. Adapt to actual generated server configuration without changing app code. Record exit status, responses and artifacts. If verifier fails, report incomplete or resume agent under remaining budget; no hand fixes. Keep benchmark task-specific code out of general engine.

## Test plan
- Fake HTTP server: multi-tool turn, correct tool IDs/order, append-only prefix invariant, reasoning/usage extension handling, malformed/failed API responses, ambiguous timeout, cancellation, max turns.
- Unit: exact edit ambiguity, path escape/symlink, bounded read/output, permissions, timeout, process cleanup, todo state, weighted cache rate, cost reservations and persisted ledger, loop warning.
- CI: GitHub Actions Linux/macOS/Windows build and tests; shell-specific tests where available. Cross-compilation alone is not runtime validation. Live benchmark on available Linux unless otherwise required. Test with mock provider before paid smoke.
- Benchmark: use fresh workspace, record toolchain/OS/model/effort/search/provider/prices/limits/cache conditions and initial setup; record any preinstalled dependencies and whether cache may be warm. No artificial cache warming/padding or needless turns. Compare successful runs only with transparent conditions and cumulative spend.

## Submission
1. Git repo of Go harness, README with build/run/config, architecture, design decisions, guardrail limitations, supported environments and actual test evidence.
2. Agent-generated Rust/Loco project.
3. Raw sanitized usage logs and final metrics for best successful run; retain evidence of total development spend as appropriate.
4. One-page write-up: what improved cache reuse, measured results, what failed, next steps. Do not invent numbers or claim unrun tests.
