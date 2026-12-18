# Benchmark metrics

One autonomous Linux ARM64 run on 16 December 2026, using
[`harness run ./rust_notes`](../../README.md) with a single
[prompt](prompt.txt). The generated application is in
[`rust_notes/notes`](../../rust_notes/notes/README.md).

## Endpoint and cache fields

Requests went to **`https://gateway.respan.ai/v1/chat/completions`**, using
`deepseek/deepseek-flash`. Respan resolved it to
`deepseek/deepseek-v4.1-flash-1214`.

**All 57 response usage records contain DeepSeek's native
`prompt_cache_hit_tokens` and `prompt_cache_miss_tokens`.**
These are not inferred from OpenAI's `cached_tokens` field. For every response,
both counters are nonnegative integers and their sum equals `prompt_tokens`.

The first response's actual `usage`:

```json
{
  "prompt_tokens": 3257,
  "prompt_cache_hit_tokens": 0,
  "prompt_cache_miss_tokens": 3257,
  "completion_tokens": 158,
  "completion_tokens_details": {"reasoning_tokens": 34},
  "total_tokens": 3415
}
```

GCoder reads these fields from each response, stores them in
[`usage.jsonl`](usage.jsonl) and accumulates them in
[`summary.json`](summary.json). The score includes the first request:

```text
sum(prompt_cache_hit_tokens)
----------------------------------------------- = 97.601346%
sum(prompt_cache_hit_tokens + prompt_cache_miss_tokens)

2,219,520 / (2,219,520 + 54,547)
```

## Results

| Metric | Result |
| --- | ---: |
| Cache hits / misses | 2,219,520 / 54,547 |
| Total input / output tokens | 2,274,067 / 29,202 |
| Model calls | 57 |
| Wall time, including generator installation and compilation | 637.367 seconds |
| Actual Respan cost | $0.03236181 |
| Conservative harness estimate | $0.06472362 |
| Compactions | 0 |
| Rust tests | 32 passed, 0 failed |

Costs were reconciled against all 57 request IDs using
`GET https://api.respan.ai/api/request-logs/{respan_log_id}/`.
[`respan.jsonl`](respan.jsonl) contains selected billing fields, not account
credentials or private account metadata. `CostNanoUSD` in the summary is the
conservative estimate in billionths of a dollar, not the provider charge.

Recompute and validate the score without an API key:

```bash
python3 benchmark/score.py
```

## Run conditions

The workspace and Cargo home started empty; Rust was installed, Loco was not.
Debug information and incremental compilation were disabled to limit disk use.
The first model request had zero hits. The run used clean harness commit
`3bc0f4325a1d235cd57a7b18f81396c28872a370`, Go 1.25.11, Rust 1.100.1,
automatic decisions, the default shell policy, a 150-call limit and a 30-minute
command timeout. Installation, scaffolding and the external curl verifier had
exact launch approvals. Keyless search was available but unused.

No manual application edits or follow-up prompts were made. The agent fixed a
test compilation error and ran tests and curl checks itself. Compaction was not
triggered, so this run does not measure its cache impact.

## Supporting logs

- [Terminal transcript](terminal.txt): agent execution, failures and recovery.
- [Independent tests and HTTP checks](independent.txt).
- [SQLite persistence across restart](restart.txt).
- [Browser interaction log](browser.txt) and [screenshot](frontend.png).

Independent checks took place after the measured run and are not included in
the cache score or wall time. The one-page write-up is supplied by the author.
