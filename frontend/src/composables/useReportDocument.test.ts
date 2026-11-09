import assert from 'node:assert/strict'
import test from 'node:test'
import { createReportDocumentSession } from '../utils/reportDocumentState'

const v1 = { message_id: 'm1', session_id: 's1', title: '报告', body_markdown: '初始正文', body_hash: 'a', revision: 1, saved: false }
const v2 = { ...v1, body_markdown: '已保存正文', body_hash: 'b', revision: 2, saved: true }

test('report saves update the saved snapshot but drafts never enter export', async () => {
  const calls: unknown[] = []
  const session = createReportDocumentSession('m1', {
    load: async () => v2,
    save: async (_, input) => { calls.push(input); return v2 },
    export: async (_, format, revision) => { calls.push([format, revision]); return new Blob(['saved']) },
  })
  await session.refresh()
  await session.exportSaved('pdf')
  assert.deepEqual(calls, [['pdf', 2]])
  assert.equal(session.state.snapshot?.body_markdown, '已保存正文')
})

test('failed saves keep the last saved version and propagate conflict', async () => {
  const conflict = { status: 409 }
  const session = createReportDocumentSession('m1', {
    load: async () => v1, save: async () => { throw conflict }, export: async () => new Blob(),
  })
  await session.refresh()
  await assert.rejects(session.save({ base_revision: 1, title: '新标题', body_markdown: '草稿' }), error => error === conflict)
  assert.equal(session.state.snapshot, v1)
  assert.equal(session.state.saving, false)
})

test('late reads cannot overwrite a newly saved version', async () => {
  let finish: (value: typeof v1) => void = () => {}
  const session = createReportDocumentSession('m1', {
    load: () => new Promise(resolve => { finish = resolve }), save: async () => v2, export: async () => new Blob(),
  })
  const pending = session.refresh()
  await session.save({ base_revision: 1, title: '报告', body_markdown: '已保存正文' })
  finish(v1)
  await pending
  assert.equal(session.state.snapshot?.revision, 2)
  assert.equal(session.state.loading, false)
})
