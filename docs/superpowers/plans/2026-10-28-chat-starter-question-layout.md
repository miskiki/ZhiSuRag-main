# Chat starter question layout Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Match the template's four-card starter-question layout while retaining agent-grounded content and existing chat behavior.

**Architecture:** Keep the existing per-agent suggestion API. Request four questions, pass response data through a small tested cap helper, and derive a compact card icon/topic from each question's wording and source. Keep the original question as the clickable prompt and do not alter follow-up question cards.

**Tech Stack:** Vue 3, TypeScript, Less, Node test runner.

**Spec:** `docs/superpowers/specs/2026-10-28-chat-starter-question-layout-design.md`

## Global Constraints

- Starter question count is at most four.
- Card text wraps within its card and never overflows horizontally.
- Every card visibly includes an icon, short topic, and original sendable question.
- Topic accents use restrained color, vector icons, and no shadows.
- Card colors remain visually subdued.
- Existing selected-agent content, refresh, and click-to-send behavior remain intact.
- Follow-up suggestions are outside scope.

## Review Focus

- API responses containing more than four questions must still render at most four.
- Long question text must wrap without clipping or horizontal overflow.
- Narrow viewports must retain a usable single-column layout.

### Task 1: Cap and restyle new-chat starter questions

**Files:**
- Create: `frontend/src/components/chat/starterQuestions.ts`
- Create: `frontend/src/components/chat/starterQuestions.test.ts`
- Modify: `frontend/src/views/chat/index.vue`
- Modify: `frontend/src/views/creatChat/creatChat.vue`
- Modify: `frontend/src/components/css/suggested-questions.less`

- [x] Add a failing unit test proving the visible starter list is capped at four.
- [x] Run the focused test and confirm it fails for the missing helper.
- [x] Add the helper and use it in both views; request `limit: 4` while preserving selected-agent knowledge scopes.
- [x] Change the starter skeleton to four cards and lay out starter cards in two columns, with one column on narrow screens.
- [x] Allow long question text to wrap within the card and soften the card border/background/text colors.
- [x] Render each card with an icon, short topic, and unchanged sendable question.
- [x] Run the focused test, full test suite, `npm run type-check`, and `npm run build` from `frontend`.
- [x] Inspect the diff and commit using the repository's required versioned commit format.

- [x] Apply final user refinement: plain SVG icon plus topic/question, no explanation/divider/badge/arrow; preserve muted accent surfaces in the platform stylesheet.
- [x] Improve storage usage, recent-chat heading, breadcrumb, and document filename readability using existing semantic colors.
