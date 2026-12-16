# GCoder

By default GCoder runs routine project builds, tests and loopback HTTP checks
without stopping for approval. **Use `--strict-shell` for unfamiliar projects**:
builds and tests can execute project code with your OS permissions.

Go coding-agent CLI for OpenAI-compatible Chat Completions APIs.
DeepSeek Flash via Respan is the benchmark default. See the
[interviewer quick reference](docs/features.md) and [benchmark guide](docs/benchmark.md).

### Features at a glance

- **Explore and edit:** rooted `ls`, `find`, `grep`, `stat`, `read`, `write` and `edit`. [Examples](#exploring-a-project)
- **Plan and follow up:** automatic prompt todos, project instructions and on-demand skills. [Project setup](#project-instructions-and-skills)
- **Run and verify:** shell permissions, timeouts and managed [background servers](#try-a-background-server).
- **Research:** switch between Firecrawl, DeepSeek and keyless search with [one setting](#switching-web-providers).
- **Measure:** private [session records](#session-records), cache accounting and a persistent DeepSeek budget.

See the [build log and screenshots guide](docs/progression.md) for the story,
or [TODO.md](TODO.md) for delivery gates.

New to the codebase? See the [file-by-file guide](docs/personal_docs/code-map.md).
The [search notes](docs/personal_docs/search.md) cover provider APIs and pricing.

## Build and run

Go 1.25+. The optional full-screen UI uses Bubble Tea and Glamour. Windows uses
`golang.org/x/sys/windows` for process management. From the repository root:

```sh
go build -o harness ./cmd/harness
./harness run
```

`./harness run --ui` opens a scrollable Markdown chat with a multiline
composer and live usage footer. Both terminals default to `--decisions ask`:
the model can offer choices with a recommendation and a delegation option.
Use `--decisions auto` to delegate routine design choices for the session.
One-shot tasks use auto and never wait for answers. Neither mode grants shell approval.

For a live endpoint, configure the model, URL and key in `.env` first (see
[Selecting a model](#selecting-a-model)). The CLI reads `.env` automatically.
If you already built the binary, just run `./harness run` in a terminal.

```text
You> Create hello.py that prints Hello and read it back.
...
Agent> I created hello.py and checked its contents.

You> Change the greeting to Hello, world!
```

- **Enter** submits one line to the configured endpoint. Opening the prompt
  sends nothing. A live request can incur charges.
- Each complete model reply and tool status appears as it arrives. There is
  no token streaming. When the model stops requesting tools, `You>` returns.
- Each **Turn** is a user prompt. `[2/60]` means the second model call for this
  prompt. `--max-turns` resets on every follow-up. History, context, jobs and
  spending remain session-wide. Reaching the call limit stops jobs and returns
  to the interactive prompt; one-shot mode exits nonzero. Context exhaustion
  stops the session. In `--ui`, **Ctrl+C** cancels only the active turn;
  **Ctrl+D** on empty input or `/exit` quits. In plain mode Ctrl+C exits.
  The session summary is written once on exit.
- `./work` is created relative to the launch directory if missing. Existing files
  are kept. `read`, `write` and `edit` are rooted there, so `hello.py` means
  `./work/hello.py`. Use `--workspace ./another-project` to select an existing
  directory explicitly. `--workspace .` grants access to the launch directory.
- `/help`, `/todos`, `/skills`, `/session` and `/exit` work locally without
  consuming model calls or starting new todos.
- `/compact [focus]` in either terminal summarizes older exchanges without creating
  a todo. It can use one billable model call. If the local checkpoint would
  not save space, GCoder skips the call. Try `/compact preserve failing tests and file paths`.
  See [compaction](docs/benchmark.md#compaction).
- In `--ui`, the single-prompt composer grows from one to five text rows
  (three to seven rows including borders). Shift+Enter adds a line when the
  terminal distinguishes it from Enter. Ctrl+J is the fallback. Paste with
  Ctrl+V or use Ctrl+G to read the clipboard directly if the terminal intercepts Ctrl+V.
  Ctrl+↑/↓ scrolls one chat line; PgUp/PgDn and the mouse wheel scroll too.
  During approvals or questions, Ctrl+↑/↓ still scrolls chat. The wheel
  scrolls long dialogs only when pointed at them. The footer shows estimated
  context usage as a percentage separately from the cache hit rate.
  Tab cycles thinking settings while idle. The footer shows the selected mode;
  the next chat request uses it. Provider support varies.
- In `--ui`, press ↑ on empty input to recall your previous prompt and ↑/↓
  to browse. `/revert` rewinds one turn and puts its prompt in the editor.
  `/revert 2` rewinds two. The last 20 turns of this session are available.
  Conversation context and todos rewind; files, jobs, usage and charges do not.
  The original transcript keeps a branch marker so `/resume` skips reverted turns.

### Open an existing project from anywhere

```sh
./harness run ./work/notes
./harness run --workspace "/home/me/My Project"
```

For a reusable command, run `go install ./cmd/harness` from this repository.
Put Go's `GOBIN` (normally `$(go env GOPATH)/bin`) on your `PATH`. With the
configuration in a trusted file outside the project:

```sh
export GCODER_ENV_FILE="$HOME/.gcoder/harness.env"
harness run .                          # current project
harness run "$HOME/projects/notes"     # another existing directory
```

`--env-file /absolute/path/to/.env` overrides `GCODER_ENV_FILE`. Without
either, GCoder reads `.env` from the **launch** directory. Selecting a different
project never loads its `.env` automatically. Relative paths resolve from
the launch directory. A positional path or `--workspace` overrides `WORKSPACE`
in the environment or config file. Only the default `./work` is auto-created.
For a missing custom directory, interactive mode asks before creating it.
One-shot mode requires the custom directory to exist. A Git repository is optional.
The model sees available runtimes and package managers. For a missing dependency,
it can propose installation, request permission for the exact shell command and
verify the result. Privileged setup may require a manual step.

### Linux and macOS tool discovery

GCoder starts non-login Bash without sourcing shell profiles. It keeps absolute
PATH entries in order, then checks `$CARGO_HOME/bin` (default `~/.cargo/bin`),
`~/.local/bin`, an absolute `$CARGO_INSTALL_ROOT/bin`, standard Homebrew paths
and system bin directories. These child-only paths include install destinations
even before they exist, so a new CLI can be used on the next tool call.
For a custom install, export its bin directory on PATH before starting GCoder.
macOS also passes through `DEVELOPER_DIR`, `SDKROOT` and `MACOSX_DEPLOYMENT_TARGET`.
On either platform, verify a small `cargo run --offline` before recommending
new compiler tools. On macOS check `xcode-select -p` and `xcrun --find clang`
if linking fails. Installation commands use the regular shell approval flow.

### Windows (PowerShell)

Install [Go 1.25+](https://go.dev/dl/) and preferably the full
[Git for Windows](https://git-scm.com/download/win) package. Reopen PowerShell
in the repository root. WSL is not required.

```powershell
go version
go build -o harness.exe ./cmd/harness
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
notepad .env
```

Save your [model settings](#selecting-a-model) and optional
[search settings](#switching-web-providers), then start the CLI:

```powershell
.\harness.exe run
```

From another directory, pass the executable, project and config paths:

```powershell
& "C:\Tools\GCoder\harness.exe" run "C:\Projects\My App" --env-file "C:\Tools\GCoder\.env"
```

GCoder creates `.\work` by default. Use `/exit` to quit. For a single
live task in an existing directory, quote paths that contain spaces:

```powershell
.\harness.exe run --workspace "C:\Projects\My App" --allow-paid --prompt "Read README.md and summarize it."
```

Check the startup `shell:` line. The agent prefers Git Bash even when you
launch from PowerShell. If Git Bash is unavailable, it uses PowerShell 7 or
Windows PowerShell. On Windows amd64, GCoder looks for MSVC x64 and the
Windows SDK in developer environment paths and standard Visual Studio folders.
It prioritizes the detected Microsoft linker over Git Bash's GNU `link`
for child builds. If linking fails, launch from **x64 Native Tools Command
Prompt for VS 2022** and retry a minimal build before installing anything.
See the [Windows test prompts and expected results](docs/windows-test.md).

### One task, then exit

Use `--prompt`, `--prompt-file` or piped stdin for a single task. Live one-shot
requests require `--allow-paid`. These are alternative examples:

```sh
./harness run --allow-paid --prompt "Read hello.py and explain it."
./harness run --allow-paid --prompt-file task.md --max-turns 5
echo "Read hello.py" | ./harness run --allow-paid
```

The final answer goes to stdout; progress, session path and summary go to
stderr. A completed answer exits 0; failure or a limit before completion exits
nonzero. A model answer is not independent verification. See `./harness run -h`.

## Exploring a project

Ask `Find Rust controllers and show where create_note is defined.` The agent
can request these native operations without starting a shell:

```text
ls    {"path":"src"}
find  {"pattern":"**/*controller*.rs"}
grep  {"pattern":"fn create_note","literal":true,"glob":"*.rs","context":2}
stat  {"path":"src/main.rs"}
```

`ls` lists one level; `stat` reports directory or file size. `grep` uses Go
regular expressions by default, with `literal`, `ignoreCase` and 0–20 context
lines. Matching lines have `file:line:` prefixes. Globs without `/` match
basenames; `**` matches zero or more directory levels. `path` defaults to `.`
for listing/search and `limit` caps results (1–1000). Recursive traversal skips
symlinks, protected files, common build/cache and dependency directories such
as `target` and `node_modules`. It does not interpret `.gitignore`.

## Project instructions and skills

Put workspace-wide instructions in the selected project's `AGENTS.md`
(`agents.md` also works). The root file is read once, bounded to 16 KiB, and
included in the stable startup prompt. Nested instructions are not auto-loaded.
Restart after changing instructions or the skill catalog.

For one quick guide, put plain Markdown in `SKILLS.md` or `skills.md` at
the workspace root. Its default name is `skills`. For reusable named skills
create `.agents/skills/review/SKILL.md`, for example:

```markdown
---
name: review
description: Check a focused code change and its tests.
---
Read the relevant tests, check edge cases, and report evidence.
```

Project skills win over matching names under `~/.agents/skills/`. `/skills`
shows the frozen catalog. Only names, sources and descriptions are included
initially. The model calls `load_skill` with `{"name":"review"}` for the body
or adds `"path":"references/checks.md"` for a packaged reference. Loading
text grants no extra permissions.

Every submitted prompt seeds an `in_progress` item. A simple seed tracks
**reply delivery** and closes when answered. If the agent edits the list,
it owns completion explicitly. `todo {}` lists items; `{"items":[{"text":"Run tests","status":"pending"}]}`
adds a step and `{"items":[{"id":2,"status":"completed"}]}` updates it.
Invalid batches change nothing. `/todos` shows the same progress locally.
Completion is a progress report, not proof of verification.

## Session records

Use `/session` or the startup path. Each run gets its own directory under
`STATE_DIR` (default `~/.gcoder`; loopback runs use `mock/`). For a prompt
that reaches the model, look for:

- `history.jsonl`: one sanitized message per line in conversation order.
- `session.jsonl`: sanitized HTTP requests, replies and local tool results.
- `usage.jsonl`: per-call usage, prompt number, call number, timing and pricing.
- `todos.jsonl`: progress snapshots; `web.jsonl` appears if web tools run.
- `summary.json`: totals, workspace, start time and stop reason on orderly exit.

Follow-ups in a running session use in-memory history. Before your first
prompt, `/resume` imports recent sanitized transcript excerpts from the latest
prior session with a summary and prompts in this workspace. Review the excerpts
before sending your next prompt. This local command makes no model call and
does not restore jobs, approval decisions, scratch outputs or live todo state.
In `ask` mode, if a reply ends with a recognizable prose decision request,
GCoder can send one metered reminder per prompt to use the question tool.

## Switching web providers

Set the keys once in `.env`, change only `SEARCH_PROVIDER`, then restart `./harness run`.
The model endpoint and model ID stay independent.

```dotenv
SEARCH_PROVIDER=firecrawl
FIRECRAWL_API_KEY=
DEEPSEEK_API_KEY=
DEEPSEEK_SEARCH_API_KEY=
```

- `auto` (example config): use `FIRECRAWL_API_KEY` first, then a dedicated
  `DEEPSEEK_SEARCH_API_KEY`, otherwise `keyless`. Selection happens once at
  startup. Explicit provider choices still require their own credentials.
- `keyless`: public queries go to Bing RSS and public URLs to Jina Reader.
  No account needed. Results can be broad or rate-limited. Set a Firecrawl
  key for better search quality. No model credentials go to either service.
- `firecrawl`: Firecrawl v2 Search and Scrape. Requires `FIRECRAWL_API_KEY`.
  Checks remaining credits before each call. Basic search uses two credits
  for up to ten results; a basic HTML fetch uses one. PDF parsing is limited to one page.
- `deepseek`: standalone DeepSeek Search and Fetch, $0.00075 per successful
  request, reserved from the cumulative DeepSeek ledger. `DEEPSEEK_SEARCH_API_KEY`
  takes priority. If omitted or blank, GCoder uses `DEEPSEEK_API_KEY`.
  With FreeInference or another gateway, put its key in `MODEL_API_KEY` and
  use a separate official DeepSeek key for search.
- `off` (default): omit both tools. Loopback model runs always disable external search.

Missing credentials stop startup before any request and name the settings to fix.
Only the selected search provider needs credentials.

Try: **Search for the Loco Rust framework, fetch the official homepage and cite the URL.**
The model sends `web_search` a `query` and optional `limit` (1–10, default 5),
or `web_fetch` a public `url`. Queries and URLs go to the selected service.
Failed requests are never rerouted. Each session allows ten combined web requests.
`web.jsonl` records the provider, operation, success and applicable DeepSeek charge.
Firecrawl credits are separate from the DeepSeek dollar budget.

## Running commands

In `./harness run`, try `Run python3 hello.py and tell me what it prints.`
The model can call `bash` with a command and an optional timeout in whole
seconds. Commands start in the selected workspace, with no interactive stdin.

- **Automatic:** workspace `cd`, `which`, `head`, `tail`, sleeps up to 10 seconds,
  common Cargo/Go/npm project tasks, `loco new`, `cargo loco start` and simple
  loopback curl requests including JSON CRUD and `-o /dev/null`. Bash and Git
  Bash check every part of `;`, `&&`, `||` and pipelines. PowerShell supports
  a smaller set of simple commands; use `curl.exe` there.
- **Ask:** other commands, including installs, external curl, arbitrary scripts,
  substitutions and output file redirects. At
  `Run "python3 hello.py"? [y/N]`, enter `y` to approve once. Enter alone
  declines. The model receives the result or refusal.
- **Deny:** obvious protected paths, workspace escapes and dangerous operations.
  A denial overrides preapproval. See [the policy](internal/permissions/shell.go).

`--strict-shell` limits automatic execution to a small inspection list and
exact preapprovals. Selected inspection commands also offer **Always allow
this command (session)** (`a`), never a prefix or permanent permission.

For a long unattended task in a trusted workspace, put the full instructions
and acceptance checks in a file. With prerequisites installed:

```sh
./harness run --allow-paid --prompt-file task.md --max-turns 120 --command-timeout 30m
```

This uses automatic decisions and the normal spending limit. For a server,
prefer a project runner with `operation: start` and inspect `status` instead
of redirecting logs. A successful HTML request does not test browser interactions.

Headless mode declines questions instead of waiting. Use `--allow-command`
once per exact command you trust, for example:

```sh
./harness run --allow-paid --allow-command 'python3 hello.py' \
  --prompt 'Run python3 hello.py and report its output.'
```

`--command-timeout 10m` or `COMMAND_TIMEOUT=10m` sets the default and maximum
duration for timed commands, including background jobs. Only `start` accepts
an explicit `"timeout":0` for services needed until stopped or session exit.
The default is 10 minutes. The model can choose a shorter timeout; for more time,
increase the configured limit before starting a new session.
Omitting `timeout` always uses the configured duration. For foreground commands the
terminal shows bounded, redacted stdout and stderr as lines arrive. For
large outputs the model gets the beginning and end, plus the exit status.
Ctrl+C cancels the current turn in `--ui`, or the session in plain mode.

### Large tool results

For ordinary outputs over 4 KiB the model receives the beginning, end and
a `read_output` ID. The harness archives sanitized output in a private temporary
file outside the workspace. The model can use `{}` to list IDs, or request
`{"id":1,"search":"error[E","limit":1024}` or `{"id":1,"offset":4096}`.
Offsets are zero-based bytes and page bodies are at most 4 KiB. The tool accepts
no filesystem paths. Historical results may differ from the current workspace.

The archive is bounded to 1 MiB per result and 32 MiB or 1,024 entries per
session, with duplicate results sharing storage. Tool-specific limits (such as
read line count and grep match count) still apply. A capped result may omit
the middle, and a full or unavailable archive is reported. Orderly exit deletes
the scratch file; saved transcripts contain the model-facing previews and pages.

Linux/macOS use Bash. Windows prefers a full [Git for Windows](https://git-scm.com/download/win)
installation (no WSL needed), then PowerShell 7 or Windows PowerShell.
The tool keeps the name `bash` and tells the model which shell is active.
A failed command is never retried under another shell. If none is available,
the native file tools still work.

**Workspace scope:** `os.Root` confines the native file tools. Shell commands
start in that directory but run with your OS permissions. Approval and filtered
environment variables are guardrails, not a sandbox. Build scripts and programs
can access files outside the workspace. Use a disposable project without secrets.

### Try a background server

Start `./harness run` and ask the following in the same conversation. This
example uses Python 3, curl and a free local port. Review the `y/N` prompts
for the server and curl commands.

```text
You> Write "hello" to hello.txt. Start python3 -u -m http.server 8000 --bind 127.0.0.1 in the background. Leave it running.
You> Use curl to fetch http://127.0.0.1:8000/hello.txt and check the server logs for the request.
You> Stop the server.
```

The model uses **one** tool named `bash` for all four operations. These are
example tool arguments, not commands you need to type:

```json
{"operation":"start","command":"python3 -u -m http.server 8000 --bind 127.0.0.1"}
{"operation":"run","command":"curl -fsS http://127.0.0.1:8000/hello.txt"}
{"operation":"status","process_id":"job-1"}
{"operation":"stop","process_id":"job-1"}
```

`run` is the default and waits for exit. `start` returns a session ID as soon
as the shell starts. Don't append `&`. A running process may still be starting
up; check readiness with a real request. `status` shows state and bounded
output on demand so logs won't interrupt typing. `stop` waits for cleanup.
Only the current session's IDs work, never arbitrary OS process IDs.

The session allows four simultaneous jobs and retains up to 16 job records,
evicting the oldest finished record first. An interactive job can survive
multiple prompts. One-shot jobs end with the task. Session exit cancels
remaining jobs using Unix process groups or Windows Job Objects.
On Unix, Ctrl+C, terminal hangup and SIGTERM trigger cleanup. A forced
`SIGKILL` cannot run cleanup and may leave Unix jobs behind.

## Try it without credits

```sh
go test -v ./cmd/harness -run TestChatFollowUp
go test -v ./cmd/harness -run TestHeadless
go test -v ./cmd/harness -run TestShellInConversation
go test -v ./internal/process -run TestBackgroundServer
go test ./...
go vet ./...
```

`TestHeadless` runs the CLI entry point against a local fake server in a temporary
workspace. The first reply requests four tools, including one denied read. The
second request must preserve the prefix, reasoning and all four ordered results.
The cache counters are fixtures, not measured provider performance.

To use your own local Chat Completions mock, point `--base-url` at its listening
port and choose an existing, disposable workspace:

```sh
./harness run --workspace ./work --base-url http://127.0.0.1:8080 --prompt "Read main.go and explain it"
```

Omit `--prompt` to chat with that same local mock from a terminal.

## Selecting a model

With no overrides the CLI uses `https://gateway.respan.ai/v1`,
`deepseek/deepseek-flash` and `RESPAN_API_KEY`. For the separate pass-through
route set `MODEL_BASE_URL=https://api.respan.ai/api/deepseek/v1` and
`MODEL_NAME=deepseek-flash`. Both require native DeepSeek cache counters.
Existing explicit FreeInference URL/model settings take precedence over defaults.

Set `MODEL_BASE_URL` and `MODEL_NAME` together in `.env`. Use the provider's
base path, including `/v1` if required; GCoder appends `/chat/completions`.
The model must support function tools and non-streaming Chat Completions.
For example, with a provider key in `MODEL_API_KEY`:

```dotenv
MODEL_BASE_URL=https://provider.example/v1
MODEL_NAME=vendor/coder
THINKING=auto
```

`--model` overrides the configured ID for one run. `--base-url` overrides the
endpoint. Live traffic requires HTTPS. Keep the provider key
paired with the chosen URL. The existing `DEEPSEEK_API_KEY` setting still works
when using the configured base URL. Use `MODEL_API_KEY` when overriding the host.

Direct Flash and the two pinned Respan routes use the Flash spending limit.
Respan estimates use the peak Flash rate card. `usage.jsonl` includes
`respan_log_id` when supplied for [actual cost lookup](https://www.respan.ai/docs/ai-gateway/spend/usage-accounting).
Check gateway pricing and
reconcile Respan request costs before relying on that estimate. For other live
models and endpoints the harness records usage, shows cost as unknown and does
not enforce a dollar cap. `--max-turns` still applies.

## SDK comparison

The optional experiment uses an alternate dependency file so the SDK and its
Go 1.26 requirement stay out of the harness build.

```sh
GOTOOLCHAIN=go1.26.0 go test -modfile=experiments/testdata/parity.mod -v ./experiments/testdata
```

Against the same fake endpoint, OpenAI Go v3.111.0 and the raw HTTP client sent
equivalent JSON and decoded matching text, function calls and usage. The SDK
needed `WithJSONSet` for `thinking` and `ExtraFields` for DeepSeek cache
counters. Its default `ToParam()` dropped `reasoning_content`; explicitly
restoring it produced matching replay. The raw client models these fields
directly. This comparison covers non-streaming function calls, not native web
tools, live model quality, billing or provider cache behavior.

`TestLoopComparison` also runs both clients through the same two-turn agent
loop with a temporary file and checks the answer. It defaults to a mock.
For an explicitly authorized live comparison, build the test binary and run
it from the repository root so it sees `.env`:

```sh
GOTOOLCHAIN=go1.26.0 go test -modfile=experiments/testdata/parity.mod -c -o ./gcoder-comparison.test ./experiments/testdata
./gcoder-comparison.test -test.v -test.run '^TestLoopComparison$' -live-comparison
```

Live mode first checks the official balance endpoint and requires $1.30
available in USD for four worst-case reservations. The two clients share the
paid ledger. Raw HTTP runs first; the second run may benefit from an already
cached prefix. This is a compatibility check, not a speed or cache benchmark.
The SDK adapter is scoped to one assistant tool batch.

## Runtime defaults

- Flags override environment, then simple `KEY=value` entries from `.env` in
  the launch directory. See `.env.example`. Mock mode uses numeric loopback
  HTTP only and sends no auth header.
- Default model `deepseek/deepseek-flash`, 60 model calls **per prompt**, up to 8,192 output tokens per call,
  five-minute HTTP timeout. `--thinking auto` uses `high` for unprefixed Flash and omits
  reasoning options for other models. Explicit `low`, `high` or `max` sends
  `reasoning_effort`. `none` disables [Flash thinking](https://api-docs.deepseek.com/guides/thinking_mode/)
  including on Respan, and omits reasoning options elsewhere. Stable system message and ordered
  schemas; append-only messages between checkpoints. `--context-limit` / `CONTEXT_LIMIT` sets
  the token window (maximum 1M). Exact `gpt-4o` and `gpt-4o-mini` IDs default
  to 128K; other IDs default to 1M. Set this explicitly for smaller models.
  The estimate uses encoded bytes, a discount for fixed English schemas,
  framing slack and prior reported usage. It is not a tokenizer. GCoder shrinks
  the response allowance and stops before calling when fewer than 256 estimated
  tokens remain. It attempts a [hybrid checkpoint](docs/benchmark.md#compaction)
  at 85% of the context window (estimated or last reported usage).
  The private transcript stays append-only.
- Use relative paths with `/`. Native tools use `os.Root`, reject symlinks,
  `.git` and real `.env` paths, and handle text up to 1 MiB. Reads default to
  200 lines; [large tool results](#large-tool-results) use short previews. Edits take one unique
  `oldText`/`newText` pair. Writes and edits replace via same-directory rename.
- [Flash peak prices](https://api-docs.deepseek.com/quick_start/pricing/)
  checked 2026-12-15: $0.006/$0.30/$1.20 per million hit/miss/output tokens.
  Costs are conservative accounting estimates, not invoices. Reserve the full
  context as misses plus output ($0.3098304) before each call. Stop if this
  would exceed 96% of the cumulative cap (at most $5). Uncertain requests
  retain their reservation. No automatic retries. Paid ledger: `~/.gcoder/spent`
  (Respan: `~/.gcoder/respan/spent`),
  independent of log location. Concurrent runs sharing a ledger fail closed;
  after a crash verify no active run and reconcile charges before clearing a stale lock.
- Private session directories under `STATE_DIR` (default `~/.gcoder`, separate
  `mock/` subtree for local tests) contain sanitized `session.jsonl`, per-call
  `usage.jsonl` and `summary.json`. Costs use billionths of a USD. Cache rate
  is total hits / total hits and misses, undefined if incomplete or empty.
  Reasoning is replayed in memory and redacted from logs. Logs may contain
  source code; review before sharing.
