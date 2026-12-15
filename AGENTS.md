# Coding-agent harness — implementation guide

Build a small, general-purpose Go CLI that autonomously completes the supplied Rust/Loco Notes API assignment using DeepSeek Flash. The harness, not the application alone, is being evaluated; primary metric is measured prompt-cache hit rate. Deadline: 22 December 2026 EOD IST; personal build target: ~1.5 days. Treat $5 as cumulative across all paid development and runs until clarified.

## Working rules
- Deliver a working headless harness first; UI and extras must not block a successful benchmark. Work milestone by milestone; test each before moving on.
- Keep code idiomatic, readable, modular, and easy to explain to a first-time Go developer. Prefer small functions, explicit types, standard library, and simple interfaces only at useful boundaries. No giant agent-loop file, speculative framework, or subagents in MVP.
- Build our own agent loop, tool dispatcher, history, budget and metrics. Use a thin raw HTTP DeepSeek client; no agent SDK. Non-streaming model responses, live tool/shell events. Execute tool calls sequentially, append all results before next request.
- Keep system instructions, initial environment and ordered tool schemas stable per session. History is append-only; never rewrite previous messages. Bound tool output before insertion. Load reference/skill content on demand.
- Verify coding changes by default; do not claim unverified success. Never hand-edit the generated Rust project for the benchmark. Keep assignment-specific logic outside the generic engine.
- Keep credentials out of source, logs and subprocess environments. Native file tools stay within authorized roots. Shell permission checks are guardrails, not a sandbox. Never exceed the authorized budget; stop conservatively if uncertain.
- Aim for Linux/macOS/Windows compatibility; distinguish actual CI/runtime verification from assumptions. Do not sacrifice the working Linux benchmark to speculative portability work.

## Read only the relevant reference
| When working on | Read |
|---|---|
| Package boundaries, implementation order, CLI | [docs/architecture.md](docs/architecture.md) |
| Provider, prompt cache, budget, logs, context | [docs/engine.md](docs/engine.md) |
| Tools, permissions, shell, skills | [docs/tools.md](docs/tools.md) |
| Interactive terminal interface | [docs/ui.md](docs/ui.md) |
| Benchmark and submission requirements | [docs/benchmark.md](docs/benchmark.md) |

Do not load every reference or copy these development instructions into the runtime agent system prompt. Use a short runtime prompt tailored to tools and task execution. If a reference conflicts with the original assignment, the assignment wins. Ask about unresolved requirements rather than silently inventing them; document implementation defaults separately from confirmed decisions.

## Start here
Read architecture and engine references. Implement and test the headless path with a fake HTTP server before a paid request. Then implement required tools and run the benchmark when authorized. Add interactive UI and extras only after the core is proven. Keep a brief progress checklist in the repository; report tests and remaining blockers honestly.
