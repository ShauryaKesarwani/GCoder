# GCoder progress

`[x]` verified · `[~]` in progress · `[ ]` pending

## Headless
- [x] Compare OpenAI Go SDK and raw HTTP using a local fake DeepSeek server.
- [x] Verify both clients through a two-turn mocked file-read loop.
- [x] Typed Flash provider, cancellation and failure handling.
- [x] Append-only loop, ordered tool batches, limits and repetition guard.
- [x] Rooted read/write/edit and tool validation.
- [x] CLI, plain progress and fake-server end-to-end test.
- [x] Configurable OpenAI-compatible base URL and model ID; verified multi-turn HTTPS mock and OpenAI cached token usage.
- [x] Persistent budget reservations and cache metrics.
- [x] Private logs and summaries.
- [x] Simplify the agent loop and explain the HTTP types, system prompt and tool dispatch.
- [x] Default to a rooted `./work` directory and keep `--workspace` available.
- [x] Plain `./harness run` conversation: follow-ups, visible replies and tools, Ctrl+C/EOF, one summary.
- [x] Verify rebuilt CLI on Linux with a local mock: terminal, cancellation during a request, `--prompt`, `--prompt-file` and multiline piped stdin.
- [x] Update README and `docs/personal_docs/code-map.md` with current commands and the two loops.
- [x] Foreground Bash: Linux runtime tested, macOS cross-built. Timeout, cancellation, filtered environment and bounded live output.
- [x] Read-only allowlist, interactive y/N, explicit denials and exact headless preapproval.
- [x] Add shell and runtime discovery to the initial prompt and a mocked tool-loop check.
- [x] Windows: Git Bash first, PowerShell fallback, Job Object cleanup. Cross-compiled Windows amd64 binary and process tests; Windows vet passed.
- [x] Linux terminal smoke test: fake model, automatic `pwd`, approved Python execution, live output, ordered tool results and Ctrl+C.
- [ ] Run native macOS and Windows shell tests, including cancellation and fallback checks.
- [ ] Managed background jobs (start/status/stop) and benchmark verification.
- [ ] Native search protocol and cost checks; grep/find/ls and todo.
- [ ] Resolve native search's multi-step request cost bound before enabling it;
  DeepSeek is the intended default, Firecrawl an optional fallback. Configuration
  labels and the blocker are documented in `.env.example` and `docs/personal_docs/search.md`.

## Later gates
- [x] One FreeInference `deepseek-v4-flash` smoke request via Go provider: valid read call, SDK decoded same response locally. Gateway uses different cache, reasoning and quota fields.
- [ ] Official DeepSeek benchmark smoke test: requires direct credentials, authorization and balance verification. Use `https://api.deepseek.com` and `deepseek-flash`.
- [ ] Run autonomous benchmark, verify independently and export sanitized evidence.
- [ ] Rich terminal UI, skills and convenience features.
- [ ] Cross-platform CI, submission README and one-page write-up.
