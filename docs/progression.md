# GCoder build log

## Highlights: MCP tool support

- New `internal/mcp` package: minimal stdio MCP client (newline-delimited JSON-RPC 2.0) with `initialize`, `notifications/initialized`, `tools/list` (paginated) and `tools/call`.
- MCP servers are configured per session with `--mcp NAME=COMMAND [ARGS...]` (repeatable) or `MCP_SERVERS` in JSON/plain form; `MCP_TIMEOUT` default 2m.
- Server tools become stable `mcp_<server>_<tool>` schemas appended after native tools, keeping prompt-cache prefixes intact. Names are sanitized and collisions rejected.
- Calls are serialized and reads and writes honor the per-call timeout. A timed-out server is terminated, with a process-tree cleanup attempt on Windows. MCP children inherit allowlisted environment variables and explicit overrides. Output is bounded, images collapse to size notes, and errors carry the last 8 KiB of stderr.
- Verified against the real Playwright MCP server (`npx @playwright/mcp@latest`): 25 tools listed, `browser_navigate` and `browser_tabs` round-trips succeeded; parameter-validation errors propagate correctly.
- Tests: fake MCP server via test-binary helper process (mcp package), registry dispatch/schema integration (tools package), config parsing (config package), and an end-to-end CLI test through `run()` with a fake model plus MCP server (cmd/harness).

## 16 December · Lessons from the Windows logs

`cargo test | tail` used to report only the exit status of `tail`. Bash
`pipefail` now preserves a failing upstream status. This is similar to checking
both Python `Popen.returncode` values instead of just the last one.

GCoder keeps live process handles outside the transcript. Think of `Jobs` as
a session-owned Python registry: a checkpoint records a snapshot, `list`
refreshes it and `wait` watches a job's completion channel while polling a
loopback endpoint. The endpoint status alone cannot establish port ownership.
The inspection guard is recomputed from the new prompt, independent of the summary.

Nullable reasoning counters distinguish zero from missing. Nested counters take
priority over top-level counters. `ProviderCostUSD` sums reported model costs;
compare `ProviderCostReports` with `Calls` before treating it as complete.
Only the conservative ledger controls spending. Cached web previews keep the
original `read_output` ID so a repeat fetch needs no new provider call.

## Highlights · 15 December 2026

- GCoder went from a single DeepSeek request to a Go CLI that can edit files, run commands and follow up in the same conversation.
- On Linux, it started a real HTTP server, fetched a page with `curl`, checked the logs and freed the port.
- A live FreeInference session used Firecrawl to search, fetch and cite a source.
- An outside-directory terminal run loaded project instructions and a named skill,
  inspected Go source with four native tools and preserved the plan across prompts.

## How it came together

### 1. Choose the client by replaying a conversation

The first experiment gave the OpenAI Go SDK and a small HTTP client the same
two-turn file-read task on a fake server. Both reached the same answer, but
the SDK needed extra handling to replay DeepSeek reasoning and read cache
counters. The [HTTP client](../internal/provider/deepseek/client.go) kept those fields explicit.
`c0e4b40` · `6d92baf`

### 2. Turn a reply into a working loop

The first tools could read, write and edit inside a workspace. The CLI then
added ordered tool execution, spending reservations and per-call usage logs.
One mock test asked for four operations, including a denied read. The next
request had to preserve the original conversation and append all four results
in order. That check proved the prefix stayed stable; the server supplied the
cache numbers. `ef16f38` → `6d92baf`

### 3. Run a server and prove it stopped

Foreground commands added approval prompts, timeouts and live output. A
server needs to keep running while the agent makes its next request, so
`bash` gained `start`, `status` and `stop`. Linux checks confirmed the port
could be reused after an explicit stop, Ctrl+C or a model endpoint returning
HTTP 503. macOS and Windows builds cross-compiled; native checks are pending.
`1537bec` → `f858456`

### 4. Give the agent access to documentation

FreeInference accepted ordinary function calls but rejected DeepSeek's native
search tool. GCoder now exposes `web_search` and `web_fetch` through an
explicitly selected provider. The live Firecrawl check used three credits.
Direct DeepSeek Search and Fetch still need a live check. The revised system
prompt also asks the agent to support success claims with tool results.
`d58048a` · `250c554`

### 5. Make a project portable

`harness run PATH` opens an existing project. A separate `--env-file` keeps
the model settings independent of that project's own `.env`. The CLI can now
run from another directory on Linux; the [build instructions](../README.md#build-and-install)
shows the equivalent Windows commands. Search configuration validates keys
before the first request.

### 6. Inspect files without shell commands

The agent gets `ls`, `find`, `stat` and `grep` as native tools. Workspace
`AGENTS.md` is read once. Skills expose a short description initially;
the body is loaded only when requested. The point is to keep the prefix
stable and the next request small. Actual cache benefit is still unmeasured.

### 7. Keep turns, todos and session records distinct

In a Linux terminal check with a local model fixture and real files, the
first prompt triggered six tool calls and a second model request. The next
prompt restarted at `[1/60]`. `/todos` and `/session` ran without model calls.

```text
── Turn 1 ──────────────────────────────
You> inspect
  [1/60] model · context ~10075/1000000
  tool "ls": ok
  tool "find": ok
  tool "stat": ok
  tool "grep": ok
  tool "load_skill": ok
  tool "todo": ok
  ...
  [2/60] model · context ~11550/1000000

Agent> Checked app.go.

── Turn 2 ──────────────────────────────
You> continue
  [1/60] model · context ~11700/1000000
```

The new ordered transcript and todo snapshots survive exit. They support
inspection, not automatic resume. [Feature reference](features.md).

### 8. Live FreeInference check · 16 December 2026

In a disposable project, `deepseek-v4-flash` had to recover three different
values: a tag from `AGENTS.md`, a code from an on-demand skill and a stock
ID from a file. A follow-up asked for the ID and tag from history alone.

The first run tried to create a todo using a guessed ID. The tool rejected
the update, and the model corrected it. After adding an explicit example to
the schema and a more specific error, a second run completed **nine tool calls
without a failure**, including listing, adding and completing todos. The model
reported the correct file size (18 bytes) and all three values. The follow-up
used one model request and no tools.

That second session used six model calls, 18,796 input tokens and 897 output
tokens. FreeInference reported 15,104 cached input tokens (80.36%). This is a
small gateway smoke test, not a DeepSeek benchmark or evidence of a cache gain.
Web search was disabled for the check.

### Next milestone

Prepare an offline rehearsal with an independent verifier before the
[official benchmark](benchmark.md).

See the [delivery checklist](../TODO.md) for current status and the
[photo guide](photos/README.md) to add screenshots to a milestone.
