# Assignment and acceptance criteria

From Prathamesh, Not Your Idea. Deadline Tuesday 22 December 2026 EOD IST. Budget US$5 DeepSeek credit; assume cumulative until he confirms otherwise. Use only provided credits. May use AI assistants for harness development, but explain every component. No hand-editing generated application code. Primary score: prompt-cache hit tokens / (hit+miss) summed over whole run. Secondary: success, total USD, turns, input/output tokens, wall time. Raw usage logs required.

## Agent task (pass as user prompt, not hardcoded in engine)
Autonomously create a Rust Notes REST API with Loco (`loco new`, REST API template, SQLite acceptable). Model `notes`: id, title, body, created_at. Implement POST /api/notes, GET /api/notes, GET /api/notes/:id, PUT /api/notes/:id, DELETE /api/notes/:id. Write tests for every endpoint; run `cargo test`, fix failures until passing. Start server, make real curl requests verifying each endpoint, stop server. No manual changes. Include final verification in todo list, report actual evidence and unresolved errors. Use normal CRUD semantics; authentication and generator permission pending clarification; don't silently impose extra requirements.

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

## Unresolved questions
Budget scope asked; assume cumulative. Confirm if needed: cold vs warm cache evaluation, unseen tasks, allowed dependency preinstallation and Loco generators, auth requirements, target platform, SDK restrictions (we chose raw HTTP regardless). Current provider model/thinking/search fields, costs and limits must be checked against official docs before paid requests. No API key or live benchmark has been provided/executed in this planning step.
