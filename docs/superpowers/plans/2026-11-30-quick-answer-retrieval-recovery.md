# Quick Answer Retrieval Recovery Implementation Plan

> **For agentic workers:** Execute this plan inline in the current isolated Codex worktree. Keep each implementation step test-first.

**Goal:** When quick-answer reranking rejects every initial candidate, perform one bounded in-scope hybrid recall and rerank the merged candidates with the same dedicated model.

**Architecture:** Reuse the existing local query expansion and `KnowledgeBaseService.HybridSearch` behavior. `PluginRerank` performs a recovery only after a successful first rerank returns no accepted candidate and query expansion is enabled; it preserves target scopes, deduplicates candidates, and applies the existing rerank model and threshold again.

**Tech Stack:** Go, existing chat pipeline plugins, Go tests.

**Spec:** `docs/superpowers/specs/2026-11-30-quick-answer-retrieval-recovery-design.md`

## Global Constraints

- Retry at most once and use at most two distinct query variants.
- Search only the current request's `SearchTargets`, preserving KB, knowledge, and tag scopes.
- Keep the sum of recovery `HybridSearch.MatchCount` values within the current expansion TopK; cover every target once when the budget permits, otherwise skip recovery.
- Honor `EnableQueryExpansion`; do not run recovery when disabled.
- Keep the configured reranker and threshold; do not add chat-model reranking or bypass low scores.
- When recovery is enabled, run it at the original threshold before any existing threshold-degradation behavior; keep that legacy behavior when recovery is disabled.
- If recovery search or reranking does not yield an accepted result, keep the existing no-evidence fallback.

## Review Focus

- First-pass accepted results do not trigger another search or rerank.
- Disabled query expansion does not trigger recovery.
- The recovery search preserves target tenant, knowledge IDs, tag IDs, and scope tag IDs.
- Duplicate candidates are reranked once and the retry remains bounded to two query variants.
- A second reranker error or another all-rejected result never exposes raw recovery candidates as answer context.

### Task 1: Add bounded quick-answer retrieval recovery

**Files:**
- Modify: `internal/application/service/chat_pipeline/query_expansion.go`
- Modify: `internal/application/service/chat_pipeline/rerank.go`
- Create: `internal/application/service/chat_pipeline/rerank_recovery_test.go`

**Interfaces:**
- Add `buildRecoveryQueries(ctx context.Context, chatManage *types.ChatManage) []string`, returning no more than two unique variants drawn from the original query and existing local keyword/phrase expansion.
- Add a shared expanded-search helper that accepts `interfaces.KnowledgeBaseService`, the current `ChatManage`, and bounded query variants, and calls `HybridSearch` within existing targets while preserving their filters.
- Extend `PluginRerank` construction with `interfaces.KnowledgeBaseService`; on an empty successful first rerank with expansion enabled, merge and deduplicate recovered candidates and invoke the same reranker again at the configured threshold.

**Steps:**
- [x] Add `TestBuildRecoveryQueries_BoundedAndUnique`; assert the original query is retained when distinct from the rewrite, variants are unique, and the result length is at most two.
- [x] Add `TestSearchExpandedQueries_RespectsGlobalMatchCountBudget`; assert the summed retrieval budget is global and each target gets a first-variant call when the budget permits.
- [x] Add `TestPluginRerank_RecoversWhenInitialRerankRejectsAll`; make the first rerank score below threshold, return one relevant chunk from recovery search, and assert a second call to the same reranker retains that chunk.
- [x] Add `TestPluginRerank_SkipsRecoveryWhenInitialRerankPasses` and `TestPluginRerank_SkipsRecoveryWhenQueryExpansionDisabled`; assert the hybrid-search fake receives zero calls in both cases.
- [x] Add `TestPluginRerank_RecoveryPreservesTargetScope`; assert recovery search receives the same knowledge base, knowledge IDs, tag IDs, scope tag IDs, and effective thresholds from the original target.
- [x] Add `TestPluginRerank_RecoveryErrorDoesNotExposeRawCandidates`; make the second rerank call fail and assert the stage does not return raw recovered candidates as accepted references.
- [x] Run `go test ./internal/application/service/chat_pipeline -run 'TestBuildRecoveryQueries_BoundedAndUnique|TestSearchExpandedQueries_RespectsGlobalMatchCountBudget|TestPluginRerank_RecoversWhenInitialRerankRejectsAll|TestPluginRerank_SkipsRecoveryWhenInitialRerankPasses|TestPluginRerank_SkipsRecoveryWhenQueryExpansionDisabled|TestPluginRerank_RecoveryPreservesTargetScope|TestPluginRerank_RecoveryErrorDoesNotExposeRawCandidates' -count=1`; it failed before implementation because the recovery helper and constructor dependency did not exist.
- [x] Implement bounded query generation, in-scope hybrid recall, deduplication, same-model reranking, and recovery telemetry.
- [x] Run the same focused test command and confirm all seven tests pass.
- [x] Run the `chat_pipeline` and service tests. The service root and chat pipeline pass; the broader `service/...` plus `agent/tools/...` run also encounters unrelated existing failures: `agent/tools` test stub lacks `ApplyManagedCreationDefaults`, and Windows test processes for `service/file`, `service/memory`, `service/metric`, and `service/retriever` exit with `0xc0000139` before reporting test cases. `internal/container` builds with `go test ./internal/container -run '^$'`.

**Commit:** The user requested a real-environment deployment. After local acceptance, create a local versioned commit and annotated tag before deployment; do not push to GitHub because no cloud push was requested.
