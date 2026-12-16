# Windows smoke test

Use Windows Terminal with PowerShell. Copy the current `harness.exe` or
build it from the updated checkout with `go build -o harness.exe ./cmd/harness`.
If Go is available, also run `go test ./...`. Full Git for Windows supplies
Git Bash; without it check that GCoder identifies PowerShell. No WSL required.

Put these settings in `.env.windows` next to the executable, using the
FreeInference credential locally. This test should not use Respan credit.

```dotenv
MODEL_BASE_URL=https://freeinference.org/v1
MODEL_NAME=deepseek-v4-flash
MODEL_API_KEY=
SEARCH_PROVIDER=keyless
THINKING=auto
MAX_TURNS=60
```

Environment variables override file settings. Confirm the endpoint in
plain mode before submitting anything. Use a new folder for each attempt.

```powershell
$project = Join-Path $env:TEMP ("GCoder Test " + [guid]::NewGuid())
.\harness.exe run "$project" --env-file .env.windows
```

Accept directory creation. Check `shell:`, `/help`, `/session` and `/exit`.
Restart with the same project:

```powershell
.\harness.exe run "$project" --env-file .env.windows --ui
```

1. Check one `›`, Shift+Enter (Ctrl+J if indistinguishable),
   growth from 3 to 7 rows, Tab while idle and Ctrl+Up/Down or wheel scrolling.
   Cycle back to auto. Paste two paragraphs with Ctrl+V; verify neither
   submits before Enter. Ctrl+G reads the clipboard directly. Stop a turn
   with Ctrl+C and verify that a follow-up still works. To recover context
   after a previous exit, use `/resume` **before** the first prompt.
   Submit this prompt:

   > Inspect this Windows workspace and identify the shell. Check Git, Rust, Cargo, Loco and SQLite availability. Do not install anything. Explain what is missing and ask me before any setup.

   If `cl` reports x86 but Rust targets x86_64, open **x64 Native Tools
   Command Prompt for VS 2022**. Run `where cl`, `where link`, and `rustc -vV`.
   Check for `Hostx64\x64\link.exe` ahead of Git's `usr\bin\link.exe`.
   If `rustc` is missing only in that prompt, GCoder also checks
   `%CARGO_HOME%\bin` (default `%USERPROFILE%\.cargo\bin`) for Rust and
   Cargo and appends it to the child PATH when both executables are present.
   Launch GCoder there. Ask it to compile and run a tiny Rust program
   in the workspace without installing anything. Verify the build before
   recommending toolchain changes.

   Check ↑ recalls a prompt, `/revert` restores it for editing, and Ctrl+↑/↓
   scrolls the conversation behind **both** approvals and choice dialogs.

2. If Go is installed, try a small project without Rust dependencies:

   > Use only the Go standard library to build a small notes HTTP server on 127.0.0.1:5173. Ask me with the question tool to choose memory or file persistence before implementing. Track work with todos. Add create/list tests, run them and fix failures. Start the server in the background, verify it responds, and leave it running.

   Choose memory. Approve expected commands only. Check `/todos` and `/session`.
   In a second PowerShell window check `Test-NetConnection 127.0.0.1 -Port 5173`.

3. Test retrieval and search:

   > Generate a temporary text file with 1,000 numbered lines and a unique random value on line 500. Read it through a tool producing the entire output. Recover the middle value using read_output, tell me its output ID, then search for the Rust programming language and fetch https://loco.rs/ and cite the page title.

4. Send `/compact preserve my storage choice, test results, output ID and server details`.
   Then ask:

   > Without re-reading source files, what did I choose, what tests actually ran, and what port is the server using? Recover the middle value again using the archived output ID. Tell me if anything is uncertain.

   Compare with the earlier results. `context compacted (model)` is the model
   path; `(local)` is fallback. A very short session may have nothing to prune.

5. Use `/exit`. The port check should now fail. Report the terminal version,
   shell, failing step, exact error and sanitized session summary. Never send `.env` files.

For a full Rust rehearsal use a **separate empty folder** and the assignment in
`benchmark/task.md`. The Linux benchmark launcher and verifier are Bash scripts.
