import assert from 'node:assert/strict'
import test from 'node:test'

import type { WorkbenchActivity } from '@/api/workbench'
import { activityI18nKey, activityParams, activityTarget } from './activity'

const base: WorkbenchActivity = {
  id: 'audit:1',
  kind: 'kb_created',
  actor_id: 'u1',
  actor_name: '张三',
  resource_name: '产品手册',
  organization_name: '',
  count: 0,
  target_type: 'knowledge_base',
  target_id: 'kb-1',
  occurred_at: '2026-10-26T09:00:00+08:00',
}

test('activity kind maps to a locale key', () => {
  assert.equal(activityI18nKey(base), 'workbench.activity.kbCreated')
  assert.equal(activityI18nKey({ ...base, kind: 'document_added' }), 'workbench.activity.documentAdded')
  assert.equal(activityI18nKey({ ...base, kind: 'kb_shared' }), 'workbench.activity.kbShared')
  assert.equal(activityI18nKey({ ...base, kind: 'agent_created' }), 'workbench.activity.agentCreated')
  assert.equal(activityI18nKey({ ...base, kind: 'member_joined' }), 'workbench.activity.memberJoined')
})

test('activity params fall back to the generic actor label', () => {
  const params = activityParams({ ...base, actor_name: '', count: 3 }, '成员')
  assert.equal(params.actor, '成员')
  assert.equal(params.name, '产品手册')
  assert.equal(params.count, 3)
})

test('activity targets resolve to existing pages', () => {
  assert.equal(activityTarget(base), '/platform/knowledge-bases/kb-1')
  assert.equal(activityTarget({ ...base, target_type: 'organization', target_id: 'org-1' }), '/platform/organizations')
  assert.equal(activityTarget({ ...base, target_type: 'agent', target_id: 'a1' }), '/platform/agents')
  assert.equal(activityTarget({ ...base, target_type: 'user', target_id: 'u2' }), '/platform/settings?section=members')
  assert.equal(activityTarget({ ...base, target_type: 'unknown', target_id: 'x' }), null)
})
