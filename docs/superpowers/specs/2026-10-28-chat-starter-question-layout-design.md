# Chat starter question layout

## Intent

Make the new-chat starter questions easier to scan while keeping the suggestions grounded in the selected agent's real configured and knowledge-backed content.

## Goals and constraints

- Show at most four starter questions, matching the template's quantity.
- Arrange cards in two columns on desktop and keep question text inside each card with natural wrapping.
- Give every card a plain vector icon, a short topic, and the original sendable suggestion question.
- Derive the topic from the suggestion's wording and source; never replace or rewrite the actual question.
- Use quiet colors that do not compete with the composer or conversation.
- Use a restrained topic accent palette with vector icons and no card shadows.
- Preserve the current suggestion endpoint, agent selection, refresh, and click-to-send behavior.
- Do not change post-answer follow-up suggestions.

## Approach

Request four suggestions from the existing agent endpoint and enforce the same cap in both starter views. Derive a compact icon and topic from each suggestion's wording and source while retaining its original question as the clickable prompt. Use soft teal, blue, amber, and violet accents by topic, keep the cards flat without shadows, and preserve responsive layout by collapsing to one column on narrow screens.

## Verification

Add a focused unit test for the four-question cap, run it, then run frontend type-check and build. Inspect the diff and verify the UI in the available browser if one is available.

## 2026-10-28 refinement

Follow the reference card structure: a plain vector icon on the left, with topic and original question on the right. Remove explanatory copy, internal divider, badge, and arrow. Preserve restrained topic colors through the platform adapter. Prefer specific question intent (authorized data, data sharing, project progress) over broad data keywords.
