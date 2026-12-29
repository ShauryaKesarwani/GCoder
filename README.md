# GCoder

A Go coding-agent CLI using DeepSeek Flash through Respan. It explores code,
edits files, runs commands and tests, and keeps context across follow-up prompts.
The agent loop and provider client are implemented directly, without an agent SDK.

## Build and run

Requires Go 1.25+. Linux/macOS use Bash. On Windows, install
[Git for Windows](https://git-scm.com/download/win) for Git Bash; GCoder falls
back to PowerShell when Bash is unavailable. WSL is not required.

Linux/macOS:

```bash
go build -o harness ./cmd/harness
./harness run ./my-project --ui
```

For simple terminal chat without the full-screen UI:

```bash
./harness run ./my-project
```

Windows PowerShell:

```powershell
go build -o harness.exe ./cmd/harness
.\harness.exe run .\my-project --ui
```

Simple terminal chat:

```powershell
.\harness.exe run .\my-project
```

Windows Git Bash:

```bash
go build -o harness.exe ./cmd/harness
./harness.exe run ./my-project --ui
```

Without `--ui`, GCoder uses simple terminal chat. With `--ui`, it uses a
more interactive full-screen interface built with Bubble Tea, including
scrolling, a multiline composer and keyboard shortcuts. Both use the same
agent and tools.

With no project argument, the workspace is `./work`,
not the current directory. Use `run .` to work in the current directory.
`go install ./cmd/harness` installs the CLI into Go's bin directory.

## Configuration

Copy `.env.example` to the launch directory's `.env` or `~/.gcoder/.env`
(`%USERPROFILE%\.gcoder\.env` on Windows), and set:

```dotenv
RESPAN_API_KEY=your-key-here
MODEL_BASE_URL=https://gateway.respan.ai/v1
MODEL_NAME=deepseek/deepseek-flash
```

CLI flags override environment variables, which override the selected file.
The launch-directory file takes precedence over the home file; they are not
merged. Use `--env-file FILE` to select one explicitly. Never commit real keys.
Other compatible providers use `MODEL_API_KEY` and their own URL/model.

Search is configured separately: `SEARCH_PROVIDER=auto` selects Firecrawl
with a key, dedicated DeepSeek search with a key, otherwise keyless Bing RSS /
Jina Reader. Set `off` to disable search.

One task and exit:

```bash
./harness run ./my-project --allow-paid --prompt "Run the tests and fix any failures."
```

Use `--prompt-file task.md` for a longer task. Defaults: 60 model calls per chat
prompt, 150 for one-shot tasks, a 10-minute command timeout and 10 web requests
per session. `./harness run -h` lists overrides.

## Commands and shortcuts

| Command | Purpose |
| --- | --- |
| `/help` | List commands |
| `/todos` | Show task progress |
| `/skills` | List discovered skills |
| `/session` | Show the session log directory |
| `/compact [focus]` | Compact older context; may use one model call |
| `/resume` | Import recent saved context for this workspace before the first prompt |
| `/revert [n]` | UI only: rewind chat and restore a prompt, not files or spending |
| `/exit` | End the session |

In `--ui`:

- **Enter:** send; **Shift+Enter / Ctrl+J:** new line.
- **↑/↓ on empty input:** recall prompts; **Ctrl+V / Ctrl+G:** paste.
- **PgUp/PgDn, mouse wheel or Ctrl+↑/↓:** scroll chat.
- **Tab:** change thinking mode while idle.
- **Ctrl+C:** stop the active turn; **Ctrl+D on empty input:** exit.

## Tools and permissions

| Tools | Purpose |
| --- | --- |
| `read`, `write`, `edit` | Workspace-rooted file access; exact-string edits |
| `grep`, `find`, `ls`, `stat` | Native code navigation |
| `bash` | Run commands; start, list, inspect, wait for and stop session jobs |
| `web_search`, `web_fetch` | Public web research with bounded results and fetch caching |
| `mcp_<server>_<tool>` | Tools from configured MCP stdio servers (e.g. Playwright browser automation) |
| `read_output` | Retrieve omitted output from a private session archive |
| `todo`, `question` | Task tracking and interactive decisions |
| `load_skill` | Load relevant project/global skill instructions on demand |

Routine builds, tests and loopback HTTP checks run automatically. Installations
and unknown commands require approval; headless tasks need exact
`--allow-command` approvals at launch. `--strict-shell` restricts project commands
to explicit approvals. `--decisions auto` delegates routine choices, not shell
permissions. A `read-only:` prompt blocks edits and shell execution for that turn.

## MCP servers

Optional Model Context Protocol servers expose external tools to the agent as
`mcp_<server>_<tool>`. The server runs on this machine as a child process and
speaks newline-delimited JSON-RPC over stdio (no API key needed):

```bash
./harness run ./my-project --mcp "playwright=npx -y @playwright/mcp@latest"
```

Or configure several servers in the environment (JSON object, JSON array of
`{name, command, args, env}`, or a single `name=command`):

```dotenv
MCP_SERVERS={"playwright":"npx -y @playwright/mcp@latest","zen":{"command":"zen-mcp","args":["--headless"]}}
MCP_TIMEOUT=120s
```

Tools load once at session start and stay stable, so prompt-cache prefixes are
unaffected. MCP children inherit an allowlist of runtime and profile variables
(such as PATH and home) plus explicitly configured server environment variables.
Only configure servers you trust. Server output is
bounded and treated as untrusted data by the agent.

Shell commands run with the user's OS permissions: **this is not a sandbox**.
Builds and tests can execute project code. Native file tools stay within their
authorized roots; provider credentials are excluded from inherited subprocess environments.

## Screenshots

<img width="1241" height="724" alt="Screenshot_20261221_014520" src="https://github.com/user-attachments/assets/d1bac82b-08fa-4b7f-bace-4c0ee4cf8e66" />
<img width="1918" height="908" alt="Screenshot_20261219_013032" src="https://github.com/user-attachments/assets/d654489a-2c37-4b21-9dde-b106ef9c6eee" />
<img width="1916" height="987" alt="Screenshot_20261216_191034" src="https://github.com/user-attachments/assets/1e6e0074-98d5-4b37-ba5a-e0881fee2800" />


## Design

- **Loop:** raw HTTP, non-streaming model responses, sequential tool calls.
  Every result in a tool batch is appended before the next request.
- **Cache:** freeze system instructions and ordered tool schemas per session;
  append history rather than rewrite it. Bound tool output and load skills only
  when needed.
- **Context:** automatic compaction near the context limit, with a checkpoint,
  retained recent exchanges and searchable output references.
- **Limits:** command timeouts, output caps, turn limits and persistent spending
  reservations. Respan Flash uses conservative rates and a maximum $5 budget;
  arbitrary compatible providers may not have known dollar pricing.
- **Packages:** `cmd/harness` handles CLI/UI; `internal/agent` owns the loop.
  Provider, tools, permissions, processes, session logs and metrics are separate.

## Submission artifacts

- [Usage log, metrics, endpoint and native cache-field explanation](benchmark/results/README.md)

## Test the harness

```bash
go test ./...
go vet ./...
```
