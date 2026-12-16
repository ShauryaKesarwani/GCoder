# Search selection and implementation status

`SEARCH_PROVIDER=auto|keyless|firecrawl|deepseek|off` selects one backend at startup.
See the [README](../../README.md#switching-web-providers) for credentials.
All adapters implement `Search` and `Fetch` in `internal/search` and return
`{title, url, text}` records. Model-visible schemas stay identical across providers.

| Operation | Provider request | Response mapping |
| --- | --- | --- |
| `web_search` | [Firecrawl POST /v2/search](https://docs.firecrawl.dev/api-reference/endpoint/search): `query`, `limit`, `sources:["web"]` | `data.web[]`: title, url, description |
| `web_fetch` | [Firecrawl POST /v2/scrape](https://docs.firecrawl.dev/api-reference/endpoint/scrape): `url`, Markdown, main content, PDF maxPages 1 | `data.metadata.title`, requested URL, `data.markdown` |
| `web_search` | [DeepSeek POST /v1/tools/search](https://api-docs.deepseek.com/guides/search/): `query`, `count`, `need_content:false` | `results[]`: title, url, summary or snippet |
| `web_fetch` | DeepSeek POST `/v1/tools/fetch`: `url` | title, requested URL, content |

Firecrawl and standalone DeepSeek use Bearer authentication. No credentials go into tool definitions.
GCoder checks [Firecrawl credits](https://docs.firecrawl.dev/api-reference/endpoint/credit-usage)
before each operation; this is a balance check, not an account-level spending lock.
DeepSeek reserves $0.00075 before each call, settles empty search results at zero
and conservatively keeps the full charge on ambiguous failures.

## Respan live check — 2026-12-16

The gateway accepted `deepseek_web_search` in Chat Completions. A single
non-thinking request reported three searches, 6,608 input tokens, five output
tokens and $0.0009942. Both gateway `/v1/tools/search` and pass-through
`/api/deepseek/v1/tools/search` returned 404. Hosted tools cannot be declared
alongside the coding functions and lack a verified whole-request cost cap.

`auto` tries Firecrawl credentials, then dedicated DeepSeek search credentials,
then `keyless`. `internal/search/keyless.go` reads titles, links and descriptions
from Bing RSS and Markdown from Jina Reader without authentication. Live GCoder
verified both with Respan. RSS relevance varies; use Firecrawl when available.

## FreeInference live check — 2026-12-15

Harvard's [model catalog](https://doc.freeinference.org/models) lists tool
calling for `deepseek-v4-flash`. The earlier `read` function call succeeded.
However, a live `POST /v1/chat/completions` with just
`{"type":"deepseek_web_search"}` in `tools` returned HTTP 400:
`tools[0].function` is required. No search ran. This is a result for this
gateway and route, not the direct DeepSeek API.

Live FreeInference + Firecrawl: one model response requested both tools,
the next cited loco.rs. Search and fetch consumed three Firecrawl credits
combined. The follow-up preserved the tool schemas and initial messages.
Official standalone DeepSeek endpoints have not been live-tested.

## Official protocol checked 2026-12-15

- [Web tools](https://api-docs.deepseek.com/guides/web_tools/):
  Flash supports `{"type":"deepseek_web_search"}` and
  `{"type":"deepseek_read_url"}` in Chat Completions. They execute on the
  provider, not through the local function dispatcher.
- Chat Completions returns `message.server_tool_calls` and citation
  `annotations`. Preserve server tool history unchanged, especially encrypted
  page `signature` fields; do not fabricate local tool results for these calls.
- [Chatbot parameters](https://api-docs.deepseek.com/guides/build_a_chatbot/#ignored-parameters):
  `max_tokens` limits **each inference step**, not the total output of the
  multi-step request. The web tools guide says "up to about 20 tool calls"
  for deep thinking search, not a guaranteed billing ceiling.
- [Pricing](https://api-docs.deepseek.com/quick_start/pricing/):
  native server-side search/fetch operations currently have no separate call
  charge; model token usage is still billed over all internal inference steps.
- [Search & Fetch](https://api-docs.deepseek.com/guides/search/):
  standalone `/v1/tools/search` and `/v1/tools/fetch` are different APIs,
  currently $0.75 per 1,000 successful requests each. They are not the free
  server-side tools and must not be substituted without accounting/authorization.

## Why native multi-step Chat Completions search stays disabled

`internal/metrics/ledger.go` reserves one full context plus one output cap.
`internal/agent/model_call.go` also assumes the response's output fits one output cap.
Native search may perform multiple billed inference steps in one request.
Simply adding the native schemas would therefore invalidate the current
reservation assumptions and could exceed the authorized cumulative $5.

Before enabling it:

1. Verify a provider-enforced total request bound or another conservative,
   documented multi-step bound; reserve it before making the request. If no
   safe bound exists, keep paid native search disabled and decide on an
   explicitly authorized, bounded alternative.
2. Add native tool serialization and lossless server-history/citation replay
   without changing earlier conversation messages or tool ordering.
3. Handle aggregated usage, server search/fetch counts and HTTP-200 error
   bodies with usage; never blindly retry uncertain billed requests.
4. Add fake-server coverage for serialization, replay, accounting and errors.
5. Only then perform an explicitly authorized live smoke test.
