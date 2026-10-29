# Document preview performance plan

User-approved scope: prevent previews and upload details from blocking controls/navigation; preserve existing permissions, file storage, parsing and retrieval.

Rollback checkpoint: annotated local Git tag `rollback/preview-performance-before-20261029` at f203d1b. Work inline in the current clean checkout.

1. Test and implement an XLSX worker retaining the workbook off the UI thread; return at most 100 rows × 50 columns of one selected sheet. Provide row/column pagination and sheet selection, preserving merged cells and CSV encodings. No full-workbook HTML transfer.
2. Abort obsolete preview downloads, terminate workers on close/switch, reject stale responses, and gate document content/preview processing on visibility. Opening a trace must not load chunk content. Retain loading/errors and cancel cleanly on route navigation.
3. Mount only one active timeline per document drawer; ignore stale timeline responses, bound default expansion, and pause work when hidden. Retain manual refresh/history/details.
4. Cache merged Markdown by content rather than re-rendering on timer updates.
5. Allow navigation outside inspection drawers; close drawers on route changes. Preserve normal modal behavior elsewhere.

Verification: failing-then-passing behavioral utility tests, relevant existing component/API tests, Vue compilation and production build to an isolated output directory (the running frontend bind-mount must not be overwritten by verification). Record baseline failures separately. Review diff before completion. No backend/embedding changes or automatic data migration.

## Results
- All five steps implemented; existing TDesign controls and four locales retained. Large text previews also use bounded pages and preserve Unicode pairs at page boundaries.
- Frontend regression suite: 452 tests passed, zero skipped/failed. Vue type checking passed. Production build passed (existing bundle-size warnings remain).
- Real Edge browser harness used a generated 12,000 × 24 workbook: 2,400 visible cells, row pagination verified. A 500-task trace initially rendered six rows and made two requests in 4.3 seconds. Sidebar navigation remained clickable; routing removed the preview DOM and stopped polling. Closing during worker processing terminated the worker. No browser page errors.
- Independent review identified stale audio responses and misplaced English keys; both were corrected and validation repeated.
- Browser harness/logs/screenshots and isolated build outputs are under `.build-tmp/`; no production data was used by those tests.
- Deployment must preserve runtime `config.js`, retain old hashed assets for already-open tabs, publish HTML after assets, and save the current static directory for rollback. Backend and data containers are outside this deployment scope.
