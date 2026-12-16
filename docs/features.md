# GCoder — interviewer quick reference

A Go coding agent that can inspect a project, change files, run commands and
verify its work. It uses a custom tool loop and raw HTTP. The assignment
measures prompt-cache reuse across an autonomous coding task.

## Try it

Build with Go 1.25+: `go build -o harness ./cmd/harness`. Configure the
provider in a private `.env` using [the example](../.env.example).

| Mode | Command |
| --- | --- |
| Plain conversation | `./harness run` |
| Full-screen conversation | `./harness run --ui` |
| Choose a project | `./harness run ./my-project` (default: `./work`) |
| Delegate design decisions | `./harness run --decisions auto` |
| Single live task | `./harness run --allow-paid --prompt "Explain this project"` |
| Task file or pipe | `./harness run --allow-paid --prompt-file task.md` or `cat task.md \| ./harness run --allow-paid` |
| Offline benchmark rehearsal | `python3 benchmark/rehearse.py` (Linux) |

In chat, Enter sends a prompt. Follow-ups retain context. In `ask` mode the
agent can offer options, a recommendation and **Decide for me**. One-shot
tasks use `auto`: choose reversible defaults, state assumptions, report blockers.
Command approvals stay separate.

**Local commands** (no model calls): `/help` controls · `/todos` progress ·
`/skills` catalog · `/session` workspace and logs · `/resume` recover context · `/exit` quit.
**`/compact [focus]`** requests a shorter context and may use one model call.
In `--ui`, ↑ recalls prompts. `/revert [n]` rewinds chat and todos and
restores an editable prompt (default one turn). Files and charges remain.

**Controls:** In `--ui`, Ctrl+C stops the current turn, `/exit` quits,
Ctrl+V or Ctrl+G pastes, and Shift+Enter or Ctrl+J inserts a line. The input grows from one to
five text rows. Tab cycles thinking modes when idle. Ctrl+↑/↓ scrolls chat even during decisions,
PgUp/PgDn or the mouse wheel scrolls, and arrows +
Enter or a number select a choice. Y approves a command once; N declines.
The UI renders Markdown, muted tool activity, a colored input area and a footer
with model, modes, elapsed time, requests, tokens, context percentage and cache rate.

## What runs behind the terminal

| Capability | Implementation |
| --- | --- |
| Agent | One sequential loop. All results in a tool batch go back together. |
| Workspace | Rooted `read`, `write`, exact `edit`, `grep`, `find`, `ls`, `stat`. |
| Commands | `bash` manages foreground commands and background servers. Routine project builds, tests and loopback HTTP checks run automatically. Bash chains are checked branch by branch. `--strict-shell` restores exact approvals for project code. Hard denials, timeouts, output caps and filtered environments. The shell is not a sandbox. |
| Research | `web_search` and `web_fetch` via Firecrawl, standalone DeepSeek, or a keyless Bing RSS / Jina Reader fallback. `auto` selects at startup. |
| Instructions | Root `AGENTS.md` at startup. Project/global `.agents/skills/*/SKILL.md` and standalone `SKILLS.md`; `load_skill` reads instructions on demand. Project skills win. |
| Planning | `todo` creates and updates steps with stable IDs. `question` collects user choices in ask mode. |
| History | Private transcript, todo snapshots, usage per call and final summary. `/resume` imports recent saved excerpts from the same workspace before the first prompt. |
| Cache and context | Fixed instructions and ordered tools for chat. Near the context limit or on `/compact [focus]`, prune older results locally, then summarize a digest with up to 8,192 output tokens. Keep a local fallback, decisions, complete recent batches and output references. One checkpoint follows the system prompt. |
| Large tool results | Send a 4 KiB head/tail preview. `read_output` searches or pages through a private, temporary session file by ID. The model can recover old evidence without repeating commands or replaying entire logs. |
| First run | No Git repository required. Chat offers to create missing project directories. The agent can propose missing prerequisites, run approved setup commands and check versions. |
| Reliability | Bash `pipefail`, job rediscovery after compaction, bounded loopback HTTP readiness and a per-prompt `read-only:` guard. |
| Measurement | `summary.json` includes shell approval outcomes, web cache hits, reasoning tokens and provider-reported USD totals with reporting counts. |
| Limits | 60 calls per chat prompt or 150 one-shot. Configurable session web quota with exact-URL fetch reuse. Persistent Flash spend reservations, no automatic paid retries. |

## Evidence and next steps

* **Platforms:** Rust compilation and execution verified through GCoder on
  Linux ARM64 and Windows x64 (Visual Studio 2022 Community). Linux and macOS
  discover Cargo and Homebrew paths without shell profiles. macOS Intel and
  Apple Silicon cross-built; native macOS untested. Windows prefers Git Bash
  and falls back to PowerShell.
* **Development:** [FreeInference smoke test](progression.md) and offline
  recovery/HTTP rehearsal. No official benchmark result yet.
* **[Benchmark](benchmark.md):** cold Respan DeepSeek Flash run, $5 final-run
  cap, Rust/Loco Notes CRUD, browser UI, tests and live curl checks. Score =
  total cache hits / (total hits + total misses), from raw provider usage.
* **Next UI work:** `@` file picker, `/` suggestions and configurable shortcuts.
