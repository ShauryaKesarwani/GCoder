# GCoder

Go coding-agent CLI for OpenAI-compatible Chat Completions APIs.
DeepSeek Flash is the default and the required benchmark model. The first working stage
supports `read`, `write`, `edit`, foreground/background `bash` and optional
`web_search` and `web_fetch`. See [TODO.md](TODO.md) for delivery gates.

New to the codebase? See the [file-by-file guide](docs/personal_docs/code-map.md).
The [search notes](docs/personal_docs/search.md) cover provider APIs and pricing.

## Build and run

Go 1.25+. Linux and macOS use the standard library. Windows also uses
`golang.org/x/sys/windows` for process management. From the repository root:

```sh
go build -o harness ./cmd/harness
./harness run
```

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
- Follow-ups share the same history and `--max-turns` limit. One model response
  is one turn. **Ctrl+C** cancels and exits; **Ctrl+D** exits at an empty prompt
  on Unix. The session summary is written once on exit.
- `./work` is created relative to the launch directory if missing. Existing files
  are kept. `read`, `write` and `edit` are rooted there, so `hello.py` means
  `./work/hello.py`. Use `--workspace ./another-project` to select an existing
  directory explicitly. `--workspace .` grants access to the launch directory.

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

## Switching web providers

Set the keys once in `.env`, change only `SEARCH_PROVIDER`, then restart `./harness run`.
The model endpoint and model ID stay independent.

```dotenv
SEARCH_PROVIDER=firecrawl
FIRECRAWL_API_KEY=
DEEPSEEK_API_KEY=
DEEPSEEK_SEARCH_API_KEY=
```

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
There is no automatic fallback. Each session allows ten combined web requests.
`web.jsonl` records the provider, operation, success and applicable DeepSeek charge.
Firecrawl credits are separate from the DeepSeek dollar budget.

## Running commands

In `./harness run`, try `Run python3 hello.py and tell me what it prints.`
The model can call `bash` with a command and an optional timeout in whole
seconds. Commands start in the selected workspace, with no interactive stdin.

- **Allow:** exact inspection commands such as `pwd`, `ls -la` and `git --version`.
- **Ask:** other commands, including tests, builds, installs and scripts. At
  `Run "python3 hello.py"? [y/N]`, enter `y` to approve once. Enter alone
  declines. The model receives the result or refusal.
- **Deny:** obvious protected paths, workspace escapes and dangerous operations.
  A denial overrides preapproval. See [the policy](internal/permissions/shell.go).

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
Ctrl+C cancels the session.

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

Only official DeepSeek Flash runs use the Flash spending limit. For other live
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
- Default model `deepseek-flash`, 80 turns, 8,192 output tokens per call,
  five-minute HTTP timeout. `--thinking auto` uses `high` for Flash and omits
  reasoning options for other models. Explicit `low`, `high` or `max` sends
  `reasoning_effort`. `none` disables [Flash thinking](https://api-docs.deepseek.com/guides/thinking_mode/)
  and omits reasoning options elsewhere. Stable system message and ordered
  schemas; append-only messages. Stop conservatively using encoded request
  bytes plus framing slack against the 1M context window.
- Use relative paths with `/`. Native tools use `os.Root`, reject symlinks,
  `.git` and real `.env` paths, and handle text up to 1 MiB. Reads default to
  200 lines; tool output is capped at 16 KiB. Edits take one unique
  `oldText`/`newText` pair. Writes and edits replace via same-directory rename.
- [Flash peak prices](https://api-docs.deepseek.com/quick_start/pricing/)
  checked 2026-12-15: $0.006/$0.30/$1.20 per million hit/miss/output tokens.
  Costs are conservative accounting estimates, not invoices. Reserve the full
  context as misses plus output ($0.3098304) before each call. Stop if this
  would exceed 96% of the cumulative cap (at most $5). Uncertain requests
  retain their reservation. No automatic retries. Paid ledger: `~/.gcoder/spent`,
  independent of log location. Concurrent runs sharing a ledger fail closed;
  after a crash verify no active run and reconcile charges before clearing a stale lock.
- Private session directories under `STATE_DIR` (default `~/.gcoder`, separate
  `mock/` subtree for local tests) contain sanitized `session.jsonl`, per-call
  `usage.jsonl` and `summary.json`. Costs use billionths of a USD. Cache rate
  is total hits / total hits and misses, undefined if incomplete or empty.
  Reasoning is replayed in memory and redacted from logs. Logs may contain
  source code; review before sharing.
