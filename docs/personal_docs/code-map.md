# Where everything lives

## Start reading here

If you know Python, start with [the inner loop](../../internal/agent/loop.go).
`func (run *Run) Ask(...)` is much like `def ask(self, ...)`: `run` is the
conversation object. A Go `struct` groups named fields like a Python dataclass.
The pair `(string, error)` means the caller checks `err != nil` instead of
catching an exception.

1. `cmd/harness/main.go`: builds the agent and picks chat or one-shot mode.
2. `cmd/harness/terminal.go`: outer loop, one user question at a time.
3. `internal/agent/loop.go`: inner loop, one or more model calls per question.
4. `internal/agent/model_call.go`: one request, including accounting.
5. `internal/provider/deepseek/api_types.go`: JSON request and response fields.
6. `internal/tools/schemas.go` and `dispatch.go`: tool descriptions and execution.

`cmd/` contains the executable entry point. `internal/` contains packages used
by this project, not a public library. The module is named `gcoder`, so imports
such as `gcoder/internal/config` refer to these local directories. A `_test.go`
file contains tests, not code executed by the normal CLI.

## Top-level files

- `AGENTS.md`: development instructions for coding agents; points to the relevant
  references. It is not the system prompt sent to DeepSeek.
- `README.md`: building, running, mock tests, experimental SDK comparison and
  current runtime defaults.
- `.env.example`: safe example settings, including the independent `SEARCH_PROVIDER` switch.
- `.env` (local, ignored): credentials/defaults read from the launch directory.
  Do not put it in model context or share it.
- `.gitignore`: excludes local credentials, generated binaries and log paths.
- `go.mod`: module name and required Go version (1.25); no harness SDK dependency.
- `TODO.md`: delivery checklist, completed gates and pending work.
- `docs/personal_docs/personal_doc.md`: personal project notes, not loaded by the runtime.

## Executable and configuration

- `cmd/harness/main.go`: handles interrupt cancellation; parses configuration;
  opens the workspace root, budget ledger and session logs; constructs the HTTP
  client and agent; prints the answer and exits nonzero on error.
- `cmd/harness/main_test.go`: end-to-end fake-server test of the headless CLI,
  ordered tool results, denied file access, logs and stable request history.
- `cmd/harness/terminal.go` and `terminal_test.go`: read one prompt, display
  the answer, repeat with the same history, and finish on Ctrl+C or EOF.
  `/help`, `/todos`, `/session`, `/skills` and `/exit` stay local.
- `cmd/harness/questions.go`: gives plain chat and the `question` tool a shared
  input stream. `internal/tools/question.go` validates choices and calls the
  terminal's `Ask` callback. Think of this like passing a Python function
  into the tool so the terminal decides how to display a question.
- `cmd/harness/tui.go`: `--ui` uses the same `Run.Ask` in a worker. Bubble Tea
  receives progress and usage events. `tui_view.go` lays out the conversation
  and footer; `tui_dialog.go` handles choices and separate shell approvals.
- `internal/config/config.go`: reads simple `.env` entries, environment and CLI
  flags; selects the task source; validates model, thinking, budget, endpoint
  authorization and private state location. Live one-shot tasks require
  `--allow-paid`. Terminal input uses the configured endpoint directly.
  `run PATH` and `--workspace` select an existing project. `WORKSPACE`
  overrides the `./work` default. `--env-file` selects a trusted file even
  outside the launch directory.
- `internal/config/config_test.go`: checks rejection of unauthorized endpoints
  and invalid budget settings.

## Agent engine

- `internal/agent/conversation.go`: the `Run` object holds the model client,
  configuration, history and counters. `Start` initializes one conversation;
  `Execute` is the one-shot shortcut for Start → Ask → Finish.
- `internal/agent/system_prompt.go`: the instructions sent to the model once
  at the start of the history. Edit this file to change agent behavior.
- `internal/agent/loop.go`: `Ask` seeds a todo, resets the per-prompt call
  counter and appends a user message. It returns on a valid reply without
  tool calls. `appendMessage` keeps an ordered sanitized transcript.
- `internal/agent/execute_tools.go`: executes each tool batch sequentially and
  appends a result for every call, including failures.
- `internal/agent/summary.go`: `Finish` prints and saves cumulative statistics.
- `internal/agent/revert.go`: saves a slice pointing to each pre-prompt history
  prefix plus a todo snapshot. Reverting changes the active branch, not the
  append-only log. `resume.go` follows branch markers when loading excerpts.
- `internal/process/msvc.go`: locates Visual Studio's x64 compiler, linker
  and SDK libraries for Windows child processes without changing system settings.
- `internal/process/shell_unix.go`: builds Linux and macOS child PATHs. Like
  Python's `subprocess.run(..., env=...)`, these overrides apply only to the
  subprocess. `Shell.Runtimes` checks the same paths for the initial prompt.
- `internal/permissions/shell.go`: checks hard denials before exact approvals.
  `routine.go` walks a parsed Bash command like Python's `ast.parse` without
  evaluating it. Every branch must qualify; `curl.go` checks individual flags
  and a single loopback URL. Unknown commands need approval.
- `internal/agent/compact.go`: makes a smaller active request when the context
  fills. Think of it as a new Python list referencing the retained messages;
  `history.jsonl` keeps the original sequence. [Cache impact](../benchmark.md#compaction).
- `internal/agent/summarize.go`: sends a bounded digest to the same model
  without tools. `/compact [focus]` passes optional priorities to this one
  request. Think of the summary limit as Python's `min(8192, window // 8,
  max(512, reclaimable_bytes // 4))`: a ceiling, not a length target.
  `send` in `model_call.go` meters the summary like a chat
  request; it never recursively calls `requestBody`. An unusable summary
  leaves the local checkpoint intact.
- `internal/tools/outputs.go`: like a Python temporary file plus a list of
  `(start, size, label)` records. `execute_tools.go` redacts output, saves it
  when long, and passes a preview to the model. `read_output` uses the ID to
  find the right record. `Finish` closes and deletes the file.
- `internal/agent/model_call.go`: serializes one request; checks estimated context;
  logs the request; reserves budget; calls the provider; records usage and
  latency; settles the reservation; validates usage and the assistant reply.
- `internal/agent/guard.go`: fingerprints tool name, canonical arguments and
  result to detect consecutive identical actions. The loop warns at three
  repeats and stops at five.
- `internal/agent/loop_test.go`: exercises turn limits, repetition stopping and
  conservative accounting for uncertain requests.

## DeepSeek HTTP provider

- `internal/provider/deepseek/api_types.go`: typed JSON requests, messages, function
  tools/calls, replies and token usage, including cache hit/miss counters.
- `internal/provider/deepseek/client.go`: builds thinking settings and sends
  non-streaming HTTP requests to `/chat/completions`; sets authentication,
  timeout and response-size limits; refuses redirects; validates assistant
  replies. It does not automatically retry billed failures.
- `internal/provider/deepseek/client_test.go`: fake-server checks for HTTP
  failures, invalid JSON, cancellation and incomplete/invalid assistant replies.

## Tools and filesystem safety

- `internal/tools/schemas.go`: stable ordered tool definitions. Only available
  shell, web and skill capabilities are advertised.
- `internal/tools/navigation.go`: `ls`, `stat`, `find` and `grep` share rooted
  traversal and exclusions. `navigation_match.go` implements `**` and matching
  lines with context, without starting a subprocess.
- `internal/tools/guidance.go`: loads the workspace `AGENTS.md`, freezes a
  catalog of project/global skills and reads selected bodies on demand.
- `internal/tools/todo.go`: one list per session. New prompts append IDs.
  Updates validate against a copy before replacing the current list.
- `internal/tools/web.go`: validates queries and URLs, caps calls, accounts for
  DeepSeek charges and returns bounded results.
- `internal/search/client.go`: provider interface, normalized result and HTTP handling.
  `firecrawl.go` and `deepseek.go` translate the same Search and Fetch operations.
- `internal/tools/dispatch.go`: turns the requested function name and JSON
  arguments into a Go function call and bounds the output.
- `internal/tools/files.go`: rooted file access, protected path checks, symlink
  rejection, bounded UTF-8 reads and temporary-file/rename writes.
- `internal/tools/dispatch_test.go`: validates tool behavior and blocked path
  escapes/protected paths.

## Shell commands: follow `python3 hello.py` through the code

1. `internal/tools/bash.go` validates the command and timeout.
2. `internal/permissions/shell.go` returns allow, ask or deny. The terminal's
   callback asks `y/N`; headless runs refuse unresolved questions.
3. `internal/process/shell.go` starts the shell in the workspace with a
   filtered environment. `output.go` limits live and retained output.
4. `shell_unix.go` uses Bash and a process group on Linux/macOS. On Windows,
   `shell_windows.go` selects Git Bash or PowerShell and `job_windows.go`
   puts the process in a Job Object before it can start child processes.
5. `internal/agent/execute_tools.go` appends diagnostics even after a failed
   command, so the model can correct a mistake on the next turn.

## Follow one prompt: “Check the inventory”

1. `Run.Start` in `conversation.go` creates a single `Todos` object and a
   `Guidance` catalog. The registry holds pointers, so every tool call sees
   the same objects. `AGENTS.md` goes into the startup prompt. A skill's
   **description** goes there too, but its instructions wait for `load_skill`.
2. `chat` in `cmd/harness/terminal.go` checks the input first. `/todos`
   prints `Todos.Display()` and goes straight back to reading input. A normal
   prompt reaches `Run.Ask`, which calls `Begin` to create task #1.
3. When the model calls `todo`, `executeTools` passes its JSON through
   `Registry.Run` in `dispatch.go` to `Todos.Run` in `todo.go`.
   `{}` lists. `{"items":[{"text":"Verify size","status":"pending"}]}`
   adds #2. `{"items":[{"id":2,"status":"completed"}]}` changes #2.
   GCoder assigns IDs. `next[id-1]` converts a one-based ID into a zero-based
   slice index. Edits apply to a copy, so a bad second edit can't leave the
   first half of a batch saved.
4. `saveTodos` writes the list to `todos.jsonl` and updates summary counts.
   The tool result goes back to the model. When an answer arrives,
   `FinishReply` closes only a simple seed. If the model edited the list,
   it must mark the tasks complete itself.

To add a **local** command, extend the switch in `chat` and update `/help`.
Use `continue` to avoid calling the model. To add a **model** tool, register
its schema in `schemas.go` and its handler in `dispatch.go`.

## Why a server needs a different wait

Think of Python's `subprocess.run()` versus `subprocess.Popen()`. Both start
a process. The difference is when the caller gets control back.

- `internal/process/shell.go`: `launch` sets up the workspace, environment,
  output and child process. Foreground `Run` calls `cmd.Wait()` immediately.
- `internal/process/jobs.go`: `Jobs.Start` calls that same `launch`, but
  runs `cmd.Wait()` in a goroutine (a lightweight concurrent Go function).
  The agent gets `job-1` immediately and can call curl while the server runs.
- `job.done` is a channel used like a Python `threading.Event`. Closing it
  means cleanup finished and the result can be read. `Status` checks without
  waiting; `Stop` cancels the command and waits for the channel to close.
- `internal/process/output.go`: a mutex protects the output buffer when the
  server writes logs at the same time as `status` reads them.
- `internal/agent/conversation.go` creates one job list per session.
  `internal/agent/summary.go` calls `StopAll` on exit, including failures.

Native file tools are rooted. Shell commands are not sandboxed.

## Budget, metrics and logs

- `internal/metrics/ledger.go`: persistent cumulative spending, an exclusive
  run lock, pre-request reservations, atomic ledger updates and settlements.
  An uncertain request retains its reservation.
- `internal/metrics/usage.go`: price/context constants, token totals, missing
  usage flags, cost calculation and weighted cache rate:
  total hit tokens / total hit-and-miss tokens.
- `internal/metrics/ledger_test.go`: persistence, locking, reservation and
  cache-accounting tests.
- `internal/session/log.go`: creates private run directories, sanitizes secrets
  and reasoning, and appends JSON log records.

Runtime artifacts live outside the target workspace:

- `~/.gcoder/spent` and `~/.gcoder/respan/spent`: direct and Respan paid
  budget ledgers, independent of log location.
- `~/.gcoder/lock/`: prevents concurrent paid runs sharing that ledger.
- `STATE_DIR/run-*/`: paid session artifacts; defaults under `~/.gcoder`.
- `STATE_DIR/mock/run-*/`: mock session artifacts.
- `history.jsonl` (one message per line), `session.jsonl` (sanitized HTTP
  requests/replies/tool results), `todos.jsonl` (snapshots), `usage.jsonl`
  (per-call accounting), `web.jsonl` (when used) and `summary.json` (aggregate
  outcome). These support inspection; restoring a session is future work.

## Optional SDK experiments

- `experiments/testdata/parity.mod`: separate module settings for SDK experiments.
- `experiments/testdata/parity.sum`: dependency checksums for that module.
- `experiments/testdata/parity_test.go`: compares raw HTTP and OpenAI Go SDK JSON,
  tool calls, usage decoding and reasoning replay against a fake endpoint.
- `experiments/testdata/loop_test.go`: compares both clients through a short
  agent loop. Defaults to a mock; explicitly selected live mode makes requests
  and uses the paid ledger.

The `testdata` location keeps these experiments out of ordinary `go test ./...`.
They do not replace the raw HTTP client used by the harness.

## Reference documents

- `docs/architecture.md`: boundaries, implementation order and CLI/config design.
- `docs/engine.md`: loop behavior, stable cache prefix, accounting and logs.
- `docs/tools.md`: tool contracts, permissions, shell, search and later skills.
- `docs/ui.md`: planned terminal interface.
- `docs/benchmark.md`: benchmark execution, evidence and submission requirements.
- `docs/assignment.md`: supplied assignment; keep task-specific application
  requirements outside the general-purpose engine.
- `docs/personal_docs/search.md`: selected search direction, official protocol references and
  the accounting blocker before native search can be enabled.

## What runs when you submit a task?

`main` reads config → opens workspace/logs/ledger → starts the agent.
Each turn reserves funds when pricing is known → sends history plus stable tools → records usage →
appends the assistant message → runs all requested local tools in order →
appends their results → repeats.

If the assistant returns a final answer without local tool calls, the question
finishes. Terminal mode waits for another question. One-shot mode exits.
The per-question call cap returns control to the terminal; a follow-up
receives a fresh allowance. Context and spend remain cumulative. Interrupts,
invalid replies, budget/context limits and repetition can end the session.
