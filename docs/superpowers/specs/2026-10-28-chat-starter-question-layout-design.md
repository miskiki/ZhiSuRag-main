# Chat starter question layout

## Intent

Make the new-chat starter questions easier to scan while keeping the suggestions grounded in the selected agent's real configured and knowledge-backed content.

## Goals and constraints

- Show at most four starter questions, matching the template's quantity.
- Arrange cards in two columns on desktop and keep question text inside each card with natural wrapping.
- Use quiet colors that do not compete with the composer or conversation.
- Preserve the current suggestion endpoint, agent selection, refresh, and click-to-send behavior.
- Do not change post-answer follow-up suggestions.

## Approach

Request four suggestions from the existing agent endpoint and enforce the same cap in both starter views. Update their shared styles to use a two-column card grid, wrapping text, and subdued surfaces. Preserve responsive layout by collapsing to one column on narrow screens.

## Verification

Add a focused unit test for the four-question cap, run it, then run frontend type-check and build. Inspect the diff and verify the UI in the available browser if one is available.
