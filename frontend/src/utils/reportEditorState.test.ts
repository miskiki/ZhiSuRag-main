import assert from 'node:assert/strict'
import test from 'node:test'
import { createReportDraft, hasReportChanges, reportExportRevision, reportSections, moveReportSection, deleteReportSection } from './reportEditorState'

const initial = { message_id: 'm1', session_id: 's1', title: '报告', body_markdown: '# 总体情况\n\n初稿', body_hash: 'a', revision: 1, saved: false }

test('unsaved draft never changes the exported revision or original snapshot', () => {
  const draft = createReportDraft(initial)
  draft.markdown = '# 总体情况\n\n未保存内容'
  assert.equal(hasReportChanges(initial, draft), true)
  assert.equal(reportExportRevision(initial), 1)
  assert.equal(initial.body_markdown, '# 总体情况\n\n初稿')
  const saved = { ...initial, revision: 2, saved: true, body_markdown: draft.markdown }
  draft.markdown = '再次修改'
  assert.equal(reportExportRevision(saved), 2)
  assert.equal(saved.body_markdown, '# 总体情况\n\n未保存内容')
})

test('chapter tree ignores fenced headings and moves a whole parent with children', () => {
  const markdown = '# 一\n正文\n## 子节\n子节内容\n```md\n# 伪标题\n```\n# 二\n| 指标 | 数值 |\n| --- | --- |\n| 人数 | 10 |\n'
  const sections = reportSections(markdown)
  assert.deepEqual(sections.map(s => s.title), ['一', '子节', '二'])
  assert.equal(moveReportSection(markdown, sections[0]!.start, 1), '# 二\n| 指标 | 数值 |\n| --- | --- |\n| 人数 | 10 |\n# 一\n正文\n## 子节\n子节内容\n```md\n# 伪标题\n```\n')
  assert.equal(deleteReportSection(markdown, sections[0]!.start), '# 二\n| 指标 | 数值 |\n| --- | --- |\n| 人数 | 10 |\n')
})

test('changing title counts as an unsaved modification and no-op remains clean', () => {
  const draft = createReportDraft(initial)
  assert.equal(hasReportChanges(initial, draft), false)
  draft.title = '新标题'
  assert.equal(hasReportChanges(initial, draft), true)
})

test('chapter moves keep a boundary when the last chapter has no trailing newline', () => {
  const moved = moveReportSection('# A\nfirst\n# B\nlast', 0, 1)
  assert.match(moved, /last\n+# A/)
  assert.deepEqual(reportSections(moved).map(section => section.title), ['B', 'A'])
})

test('chapter offsets match CRLF sources and reference definitions', () => {
  const markdown = '[source]: https://example.com\r\n\r\n# A\r\n正文\r\n# B\r\n结论\r\n'
  const sections = reportSections(markdown)
  assert.equal(sections[0]!.start, markdown.indexOf('# A'))
  assert.equal(sections[1]!.start, markdown.indexOf('# B'))
  assert.equal(deleteReportSection(markdown, sections[1]!.start), markdown.slice(0, markdown.indexOf('# B')))
})
