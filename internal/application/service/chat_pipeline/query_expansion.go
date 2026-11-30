package chatpipeline

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// runQueryExpansion performs query expansion when initial recall is low.
// It generates query variants and runs concurrent retrieval across search targets.
func (p *PluginSearch) runQueryExpansion(ctx context.Context, chatManage *types.ChatManage) []*types.SearchResult {
	pipelineInfo(ctx, "Search", "recall_low", map[string]interface{}{
		"current":   len(chatManage.SearchResult),
		"threshold": chatManage.EmbeddingTopK,
	})
	expansions := p.expandQueries(ctx, chatManage)
	if len(expansions) == 0 {
		return nil
	}

	pipelineInfo(ctx, "Search", "expansion_start", map[string]interface{}{
		"variants": len(expansions),
	})
	expTopK := max(chatManage.EmbeddingTopK*2, chatManage.RerankTopK*2)
	expKwTh := chatManage.KeywordThreshold * 0.8
	return searchExpandedQueries(ctx, p.knowledgeBaseService, chatManage, expansions, expTopK, expKwTh, 0)
}

const maxRecoveryQueryVariants = 2

// buildRecoveryQueries generates a small set of queries for the single
// rerank-recovery pass. The already-reranked rewrite is excluded; the original
// user query and local keyword/phrase variants provide complementary wording.
func buildRecoveryQueries(ctx context.Context, chatManage *types.ChatManage) []string {
	if chatManage == nil || strings.TrimSpace(chatManage.RewriteQuery) == "" {
		return nil
	}

	queries := make([]string, 0, maxRecoveryQueryVariants)
	seen := map[string]struct{}{strings.ToLower(strings.TrimSpace(chatManage.RewriteQuery)): {}}
	add := func(query string) {
		query = strings.TrimSpace(query)
		if query == "" {
			return
		}
		key := strings.ToLower(query)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		queries = append(queries, query)
	}

	add(chatManage.Query)
	localVariants := (&PluginSearch{}).expandQueries(ctx, chatManage)
	for _, query := range localVariants {
		add(query)
		if len(queries) == maxRecoveryQueryVariants {
			break
		}
	}
	return queries
}

// searchExpandedQueries runs bounded hybrid searches while preserving each
// target's knowledge, tag, and effective recall-threshold scope.
func searchExpandedQueries(
	ctx context.Context,
	knowledgeBaseService interfaces.KnowledgeBaseService,
	chatManage *types.ChatManage,
	queries []string,
	matchCount int,
	keywordThreshold float64,
	maxTotalResults int,
) []*types.SearchResult {
	if knowledgeBaseService == nil || chatManage == nil || matchCount <= 0 || len(queries) == 0 {
		return nil
	}

	// Concurrent expansion retrieval across queries and search targets. Results
	// are stored by job position so candidate order stays stable after joining.
	type searchJob struct {
		query      string
		target     *types.SearchTarget
		matchCount int
	}
	jobs := make([]searchJob, 0, len(queries)*len(chatManage.SearchTargets))
	validTargetCount := 0
	for _, target := range chatManage.SearchTargets {
		if target != nil && target.KnowledgeBaseID != "" {
			validTargetCount++
		}
	}
	for _, query := range queries {
		for _, target := range chatManage.SearchTargets {
			if target != nil && target.KnowledgeBaseID != "" {
				jobs = append(jobs, searchJob{query: query, target: target, matchCount: matchCount})
			}
		}
	}
	if len(jobs) == 0 {
		return nil
	}
	if maxTotalResults > 0 && validTargetCount > maxTotalResults {
		pipelineWarn(ctx, "Search", "expansion_budget_insufficient", map[string]interface{}{
			"target_count": validTargetCount,
			"result_limit": maxTotalResults,
		})
		return nil
	}
	if maxTotalResults > 0 && len(jobs) > maxTotalResults {
		// Jobs are ordered by query then target, so the first variant still
		// reaches every target before the budget is spent on another variant.
		jobs = jobs[:maxTotalResults]
	}
	if maxTotalResults > 0 {
		remainingBudget := maxTotalResults
		for i := range jobs {
			jobsLeft := len(jobs) - i
			jobBudget := remainingBudget / jobsLeft
			if remainingBudget%jobsLeft > 0 {
				jobBudget++
			}
			jobs[i].matchCount = jobBudget
			remainingBudget -= jobBudget
		}
	}

	resultsByJob := make([][]*types.SearchResult, len(jobs))
	var wg sync.WaitGroup
	capSem := min(16, len(jobs))
	sem := make(chan struct{}, capSem)
	pipelineInfo(ctx, "Search", "expansion_concurrency", map[string]interface{}{
		"jobs":              len(jobs),
		"cap":               capSem,
		"max_total_results": maxTotalResults,
	})
	for i, job := range jobs {
		wg.Add(1)
		go func(i int, job searchJob) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			vectorThreshold, effectiveKeywordThreshold := job.target.RecallThresholds(
				chatManage.VectorThreshold,
				keywordThreshold,
			)
			params := types.SearchParams{
				QueryText:             job.query,
				VectorThreshold:       vectorThreshold,
				KeywordThreshold:      effectiveKeywordThreshold,
				MatchCount:            job.matchCount,
				TagIDs:                job.target.TagIDs,
				ScopeTagIDs:           job.target.ScopeTagIDs,
				DisableVectorMatch:    false,
				DisableKeywordsMatch:  false,
				SkipContextEnrichment: true,
			}
			if job.target.Type == types.SearchTargetTypeKnowledge {
				params.KnowledgeIDs = job.target.KnowledgeIDs
			}
			results, err := knowledgeBaseService.HybridSearch(ctx, job.target.KnowledgeBaseID, params)
			if err != nil {
				pipelineWarn(ctx, "Search", "expansion_error", map[string]interface{}{
					"kb_id": job.target.KnowledgeBaseID,
					"error": err.Error(),
				})
				return
			}
			for _, result := range results {
				if result != nil {
					result.KnowledgeBaseID = job.target.KnowledgeBaseID
				}
			}
			if len(results) > 0 {
				pipelineInfo(ctx, "Search", "expansion_hits", map[string]interface{}{
					"kb_id": job.target.KnowledgeBaseID,
					"query": job.query,
					"hits":  len(results),
				})
			}
			for _, result := range results {
				if result != nil {
					resultsByJob[i] = append(resultsByJob[i], result)
				}
			}
		}(i, job)
	}
	wg.Wait()

	var expandedResults []*types.SearchResult
	for _, results := range resultsByJob {
		expandedResults = append(expandedResults, results...)
		if maxTotalResults > 0 && len(expandedResults) >= maxTotalResults {
			if len(expandedResults) > maxTotalResults {
				expandedResults = expandedResults[:maxTotalResults]
			}
			break
		}
	}
	if len(expandedResults) > 0 {
		pipelineInfo(ctx, "Search", "expansion_done", map[string]interface{}{
			"added": len(expandedResults),
		})
	}
	return expandedResults
}

// expandQueries generates query variants locally without LLM to improve keyword recall.
// Uses simple techniques: word reordering, stopword removal, key phrase extraction.
func (p *PluginSearch) expandQueries(ctx context.Context, chatManage *types.ChatManage) []string {
	query := strings.TrimSpace(chatManage.RewriteQuery)
	if query == "" {
		return nil
	}

	expansions := make([]string, 0, 5)
	seen := make(map[string]struct{})
	seen[strings.ToLower(query)] = struct{}{}
	if q := strings.ToLower(chatManage.Query); q != "" {
		seen[q] = struct{}{}
	}

	addIfNew := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || len(s) < 3 {
			return
		}
		key := strings.ToLower(s)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		expansions = append(expansions, s)
	}

	// 1. Remove common stopwords and create keyword-only variant
	keywords := extractKeywords(query)
	if len(keywords) >= 2 {
		addIfNew(strings.Join(keywords, " "))
	}

	// 2. Extract quoted phrases or key segments
	phrases := extractPhrases(query)
	for _, phrase := range phrases {
		addIfNew(phrase)
	}

	// 3. Split by common delimiters and use longest segment
	segments := splitByDelimiters(query)
	for _, seg := range segments {
		if len(seg) > 5 {
			addIfNew(seg)
		}
	}

	// 4. Remove question words (什么/如何/怎么/为什么/哪个 etc.)
	cleaned := removeQuestionWords(query)
	if cleaned != query {
		addIfNew(cleaned)
	}

	// Limit to 5 expansions
	if len(expansions) > 5 {
		expansions = expansions[:5]
	}

	pipelineInfo(ctx, "Search", "local_expansion_result", map[string]interface{}{
		"variants": len(expansions),
	})
	return expansions
}

// Common Chinese and English stopwords
var stopwords = map[string]struct{}{
	"的": {}, "是": {}, "在": {}, "了": {}, "和": {}, "与": {}, "或": {},
	"a": {}, "an": {}, "the": {}, "is": {}, "are": {}, "was": {}, "were": {},
	"be": {}, "been": {}, "being": {}, "have": {}, "has": {}, "had": {},
	"do": {}, "does": {}, "did": {}, "will": {}, "would": {}, "could": {},
	"should": {}, "may": {}, "might": {}, "must": {}, "can": {},
	"to": {}, "of": {}, "in": {}, "for": {}, "on": {}, "with": {}, "at": {},
	"by": {}, "from": {}, "as": {}, "into": {}, "through": {}, "about": {},
	"what": {}, "how": {}, "why": {}, "when": {}, "where": {}, "which": {},
	"who": {}, "whom": {}, "whose": {},
}

// Question words in Chinese
var questionWords = regexp.MustCompile(`^(什么是|什么|如何|怎么|怎样|为什么|为何|哪个|哪些|谁|何时|何地|请问|请告诉我|帮我|我想知道|我想了解)`)

func extractKeywords(text string) []string {
	words := tokenize(text)
	keywords := make([]string, 0, len(words))
	for _, w := range words {
		lower := strings.ToLower(w)
		if _, isStop := stopwords[lower]; !isStop && utf8.RuneCountInString(w) > 1 {
			keywords = append(keywords, w)
		}
	}
	return keywords
}

func extractPhrases(text string) []string {
	// Extract quoted content
	var phrases []string
	re := regexp.MustCompile(`["'"'「」『』]([^"'"'「」『』]+)["'"'「」『』]`)
	matches := re.FindAllStringSubmatch(text, -1)
	for _, m := range matches {
		if len(m) > 1 && len(m[1]) > 2 {
			phrases = append(phrases, m[1])
		}
	}
	return phrases
}

func splitByDelimiters(text string) []string {
	// Split by common delimiters
	re := regexp.MustCompile(`[,，;；、。！？!?\s]+`)
	parts := re.Split(text, -1)
	var result []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}

func removeQuestionWords(text string) string {
	return strings.TrimSpace(questionWords.ReplaceAllString(text, ""))
}

func tokenize(text string) []string {
	var tokens []string
	var current strings.Builder
	currentIsHan := false

	flush := func() {
		if current.Len() == 0 {
			return
		}

		if currentIsHan {
			// Use the existing search-mode dictionary for continuous Chinese text.
			for _, word := range types.Jieba.CutForSearch(current.String(), true) {
				word = strings.TrimSpace(word)
				if word != "" {
					tokens = append(tokens, word)
				}
			}
		} else {
			tokens = append(tokens, current.String())
		}

		current.Reset()
		currentIsHan = false
	}

	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			if current.Len() > 0 && !currentIsHan {
				flush()
			}
			currentIsHan = true
			current.WriteRune(r)
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if current.Len() > 0 && currentIsHan {
				flush()
			}
			currentIsHan = false
			current.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return tokens
}
