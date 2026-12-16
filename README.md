# GCoder

A Go coding agent that explores a project, edits files, runs commands and tests,
and keeps the conversation going. It uses a custom agent loop and raw HTTP with
OpenAI-compatible model APIs. DeepSeek Flash through Respan is the default.

## Start with the interactive UI

After building and adding your model key below:

**Linux / macOS**

```bash
./harness run ./my-project --ui
```

**Windows PowerShell**

```powershell
.\harness.exe run .\my-project --ui
```

Choose any project directory. Missing custom directories need your approval.
**Without a directory, GCoder uses `./work`—not your current folder.**
To work in the current folder, explicitly use `run . --ui`.

## Build and install

Install [Go 1.25 or newer](https://go.dev/dl/) and Git, then get the source:

```bash
git clone https://github.com/ShauryaKesarwani/GCoder.git
cd GCoder
```

**Linux / macOS**

```bash
go build -o harness ./cmd/harness
./harness run ./my-project --ui
```

**Windows PowerShell**

```powershell
go build -o harness.exe ./cmd/harness
.\harness.exe run .\my-project --ui
```

For a `harness` command available from other directories, run this from the
source repository on any platform:

```bash
go install ./cmd/harness
```

Add Go's bin directory to `PATH` (normally `~/go/bin`, or
`%USERPROFILE%\go\bin` on Windows). Then use:

```bash
harness run ./my-project --ui
```

Linux/macOS use Bash. Windows prefers Git Bash from
[Git for Windows](https://git-scm.com/download/win), with PowerShell as fallback;
WSL is not required. Rust projects need Rust/Cargo and a working native linker.
On Windows that usually means Visual Studio C++ Build Tools and a Windows SDK;
on macOS, Xcode Command Line Tools.

Linux has runtime tests; Windows has user-verified Rust builds. macOS builds
have been cross-compiled, but native macOS runtime verification is pending.

## Configure once

Copy `.env.example` to either:

- **`~/.gcoder/.env`** for use from anywhere
  (`%USERPROFILE%\.gcoder\.env` on Windows).
- **`.env` in the directory you launch from** for local settings.

Add your key in that private file:

```dotenv
RESPAN_API_KEY=your-key-here
MODEL_BASE_URL=https://gateway.respan.ai/v1
MODEL_NAME=deepseek/deepseek-flash
```

**No environment-variable export or `--env-file` is required.** A launch-directory
`.env` takes precedence over the home file; files are not merged.
`~/.gcoder/harness.env` is also recognized as a legacy fallback.
An explicitly selected different project does not supply configuration automatically.
Only run from directories whose `.env` you trust.

CLI flags override environment variables, which override the selected file.
`--env-file FILE` and `GCODER_ENV_FILE` remain optional explicit overrides.
Never commit real keys. Sending prompts to a live model can incur charges.

For other compatible providers, change the URL/model and use `MODEL_API_KEY`.
Search defaults in the example to `auto`: Firecrawl with a key, then dedicated
DeepSeek search credentials, otherwise best-effort keyless Bing RSS/Jina Reader.
Use `SEARCH_PROVIDER=off` to disable web tools.

## What you can do

- Read, search and edit code with native workspace-rooted tools.
- Run builds/tests and manage background servers with live tool output.
- Ask follow-up questions, delegate decisions, or review proposed choices.
- Load project `AGENTS.md` and relevant project/global skills.
- Track todos, session history, tokens, cache reuse and estimated spending.
- Compact older context automatically at 85%, or use `/compact`.

Routine project commands are allowed by default. **Use `--strict-shell` for
unfamiliar projects.** Commands run with your OS permissions: the shell is not
a sandbox, and builds/tests can execute project code. Custom providers may not
have known pricing or dollar-budget enforcement.

### Everyday controls

- **Enter:** send. **Shift+Enter / Ctrl+J:** new line.
- **PgUp/PgDn / mouse wheel:** scroll. **Tab:** cycle thinking mode while idle.
- **Ctrl+C:** cancel the active UI turn. **Ctrl+D on empty input / `/exit`:** exit.
- **`/help`:** current command list. **`/todos`, `/skills`, `/session`:** inspect state.

Plain chat: `harness run ./my-project` (omit `--ui`).
One task and exit:

```bash
harness run ./my-project --allow-paid --prompt "Run tests and explain any failures."
```

Defaults: `./work`, 60 model calls per chat prompt or 150 for one-shot tasks,
10-minute command timeout. `MAX_TURNS` or `--max-turns` overrides both modes.
Web tools share 10 provider calls per session (`MAX_WEB_REQUESTS` or
`--max-web-requests`, 1–100). Successful repeat fetches of the exact URL
reuse the saved page, even after the allowance runs out.

Prefix a prompt with `read-only:` to block file edits and shell execution for
that turn. GCoder also recognizes common standalone explanation requests.
Native inspection tools and background job `list`/`status` remain available.
Bash and Git Bash use `pipefail` so a successful `tail` cannot hide a failed test.
The agent can `wait` for a loopback HTTP status while a managed job is alive
(30 seconds by default, up to 120 within the command timeout). Strict mode
uses preapproved verification commands instead.
Session records live under `~/.gcoder`; `/session` shows the actual location.
Use `harness run -h` for all options.

## Benchmark

The target is an autonomous Linux Rust/Loco Notes application with a minimal
browser UI, endpoint tests and real HTTP verification. Cache reuse is measured
from provider-reported hit/miss tokens, alongside cost, time and correctness.

**The final Linux benchmark has not been completed.** Results, the generated
application and verification evidence will be added after that run. Mock
rehearsals and gateway smoke checks are not a successful application benchmark.

## Design

`cmd/harness` connects the UI to one shared agent engine in `internal/agent`.
The engine sends history to the model, executes requested tools sequentially
and returns all results before the next request. System instructions and tool
definitions stay fixed; history grows by appending until a logged compaction
checkpoint. HTTP, tools, permissions, process management and accounting are
separate packages.

## Development checks

```bash
go test ./...
go vet ./...
```

These run harness checks, not the paid application benchmark.
