# Search selection and implementation status

Decision: use **DeepSeek native web search first**. Keep **Firecrawl** as an
optional third-party fallback only if native search causes problems. Do not
switch providers silently or assume a third-party service is always free.

`.env.example` labels `SEARCH_PROVIDER=deepseek`, the alternative `firecrawl`,
and its optional `FIRECRAWL_API_KEY`. These are configuration intentions:
**the base harness does not consume SEARCH_PROVIDER or expose search yet**.
The Firecrawl key is already included in configuration redactions, but that
does not mean a Firecrawl client exists.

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
  multi-step request.
- [Pricing](https://api-docs.deepseek.com/quick_start/pricing/):
  native server-side search/fetch operations currently have no separate call
  charge; model token usage is still billed over all internal inference steps.
- [Search & Fetch](https://api-docs.deepseek.com/guides/search/):
  standalone `/v1/tools/search` and `/v1/tools/fetch` are different APIs,
  currently $0.75 per 1,000 successful requests each. They are not the free
  server-side tools and must not be substituted without accounting/authorization.

## Why it is not enabled yet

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

For Firecrawl, first verify the current free-credit allowance, credit costs and
overage behavior for the user's account. Selecting the fallback must never
silently authorize paid usage. Its client and tools are not implemented here.
