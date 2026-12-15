ASSIGNMENT: BUILD A CODING-AGENT HARNESS IN GO
From: Prathamesh, Not Your Idea
Deadline: Tuesday, 22 December 2026 (end of day, IST)
Budget: US$5 of DeepSeek API credit (the key will be shared with you separately)

1. GOAL
Build a small coding-agent harness in Go that uses DeepSeek Flash
(model name: deepseek-flash) as its main model. To prove it works, the
harness must autonomously build, test and run a REST API in Rust using
Loco (loco.rs).
We are judging the harness, not just the Rust code. The primary score
is how efficiently it uses the DeepSeek prompt cache.

2. REQUIREMENTS
Harness
- Written in Go. A CLI is fine; no UI needed.
- Agent loop: send messages, run the tool calls the model returns,
feed results back, repeat until the task is done or a turn/budget
limit is hit.
- The main loop uses deepseek-flash via the DeepSeek API
(OpenAI-compatible, tool calling).
- Tools matching the standard pi.dev set: read, write, edit
(exact-string replace), bash (with timeout and output cap). Nice to
have: grep, find, ls.
- A web search tool. Use DeepSeek's if available, otherwise any search
API, and tell us which.
- Guardrails: command timeout, output truncation, max turns, and a
hard stop on spend so you stay within US$5.

The task your harness must complete: a Notes API in Rust with Loco
- Create the app with `loco new` (REST API template; SQLite is fine).
- Model `notes`: id, title, body, created_at.
- Endpoints: POST /api/notes, GET /api/notes, GET /api/notes/:id, PUT
/api/notes/:id, DELETE /api/notes/:id.
- Tests for every endpoint. The agent runs `cargo test` and fixes
failures until they pass.
- The agent also starts the server and verifies it with real curl requests.
- Success means tests pass, the server starts and the curl checks
work, with no hand-editing of code.

3. METRICS
1. Cache hit rate (primary): prompt_cache_hit_tokens / (hit + miss
tokens), summed over the whole run, from each response's usage field.
2. Task success: tests pass, server runs, curl checks pass.
3. Total cost in US$.
4. Efficiency: number of turns, total input/output tokens, wall-clock time.

Log every API call's usage and print a final summary. Please submit
the raw log too.
Hint: DeepSeek caches on a repeated prompt prefix. Keep the system
prompt and tool definitions fixed and in a stable order, only append
to the conversation, and never rewrite earlier messages.

4. DELIVERABLES
1. Go source in a Git repo, with a README (build, run, design notes).
2. The Rust/Loco project your harness produced.
3. The full usage log and metrics summary for your best run.
4. A one-page write-up: what raised your cache hit rate, what failed,
what you would do next.

5. RULES
- Use only the credits provided. Keep the API key in an environment
variable and never commit it.
- You may use AI assistants, but be ready to explain every part of your harness.
- Ask questions before assuming.
