# Excel chunking implementation plan

**Goal:** Apply existing upload chunking settings to spreadsheet metadata while preserving schema retrieval and keeping embedding inputs bounded.

**Spec:** User-approved design in this chat: reuse selected strategy and size, retain table/field context and relationships, split oversized model inputs, read all schema fragments. Do not change unrelated business behavior.

**Architecture:** Keep original spreadsheet storage and DuckDB loading unchanged. Split generated summary/column descriptions using resolved upload settings and the existing chunker. Bound final embedding content using the provider tokenizer when available; otherwise use a conservative UTF-8 byte budget. Keep chunk types and source offsets for schema reconstruction.

**Tech stack:** Existing Go services, chunker, HTTP transport and tests; Docker Go builder.

## Constraints and review focus
- No database migration, frontend redesign, new dependency or model startup change.
- Preserve Unicode, units, field names and complete description content.
- Honor upload overrides and keep unrelated text ingestion unchanged.
- Include context in the token budget; handle unsupported tokenizer endpoints and cancellation.
- Read beyond 100 fragments and reconstruct overlaps; retain legacy two-chunk support.
- Verify chosen strategies, default config, very long fields, short legacy descriptions and provider errors.

## Tasks
- [x] Add failing regression tests for configured table splitting, token limits and schema pagination/reconstruction.
- [x] Add table-scoped input sizing with the existing safe embedding HTTP client; test actual tokenizer and fallback behavior.
- [x] Resolve upload configuration, split descriptions and preserve source offsets, types and links; index EmbeddingContent.
- [x] Page through all schema chunks and reconstruct ordered descriptions without overlap duplication.
- [x] Run focused and related regression suites, review diff, record limitations and deployment requirements.

Execution: implement inline in the existing clean checkout; user has explicitly authorized this scoped implementation. Do not redeploy or mutate existing knowledge records.

## Validation and operational notes
- Focused regressions pass, including all five existing strategies, source coverage/offsets, Unicode and long titles, cancellation, overlap reconstruction and schema pagination beyond 100 fragments.
- An HTTP integration test uses the real embedding client with a mock tokenizer and an embedding endpoint that rejects inputs over 512 tokens; all generated fragments embed successfully.
- Related suites pass: service, agent/tools, models/embedding, chunker, chat_pipeline and retriever. Four existing tests require exclusion in this environment: three `TestAzureOpenAIEmbedderBatchEmbed...` tests and `TestUpdateMCPService_AppliesNonScalarUpdateWithoutName`; their example DNS names resolve to restricted 198.18.* addresses and fail SSRF checks. Production security checks were not changed.
- `go build -o /tmp/zhishu-excel-check ./cmd/server` passes in the existing Docker builder.
- Final table-metadata input budget is capped at 511 (or a smaller configured token limit/model truncation limit), including repeated context. Character size and token limit remain distinct; the selected character size is an upper bound, and safety splitting may yield smaller chunks.
- Unsupported optional tokenizer endpoints use UTF-8 byte count plus two special-token slots; no text is truncated. Provider-specific tokenizers other than the compatible `/tokenize` endpoint are not introduced.
- After the user supplied the correct endpoint, a live smoke test against `192.168.10.28:8083` passed: 11 generated table-metadata chunks embedded, maximum final input 174 tokens, 2560 dimensions. This verifies actual tokenization/embedding without writing files or vectors to the knowledge base. Real-file upload and retrieval quality are not claimed. Deploy a rebuilt backend and reprocess affected files to adopt the new chunks; existing records are not rewritten automatically.
- Independent read-only review found no correctness blocker. Its optional-tokenizer compatibility consideration was addressed with failing-then-passing regressions for gateway HTML, missing tokens and invalid empty token arrays; these responses now use the conservative budget.
