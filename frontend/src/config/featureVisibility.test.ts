import assert from 'node:assert/strict'
import test from 'node:test'
import { isVisibleAgentEvent, isVisibleApiCapability, isVisibleMention, isVisibleReference, isVisibleSettingsService, isVisibleTool } from './featureVisibility'
import { normalizeSettingsSection } from './settingsRoute'

test('suspended services are hidden and old links return to general settings', () => {
  for (const section of ['websearch', 'mcp', 'platform-api-keys']) {
    assert.equal(isVisibleSettingsService(section), false)
    assert.equal(normalizeSettingsSection(section), 'general')
  }
  assert.equal(normalizeSettingsSection('members'), 'members')
  assert.equal(normalizeSettingsSection('system-audit-log'), 'system-audit-log')
})

test('tool cards and capability selectors exclude suspended services', () => {
  const events = [
    { type: 'tool_call', tool_name: 'web_fetch' },
    { type: 'tool_call', tool_name: 'mcp_server_lookup' },
    { type: 'tool_approval_required' },
    { type: 'mcp_oauth_required' },
    { type: 'tool_call', tool_name: 'search_knowledge' },
    { type: 'answer' },
  ]
  assert.deepEqual(events.filter(isVisibleAgentEvent), events.slice(-2))
  assert.deepEqual(['manage_web_search', 'manage_mcp_services', 'manage_agents'].filter(isVisibleApiCapability), ['manage_agents'])
})

test('service-specific tools, mentions and references are filtered independently', () => {
  assert.deepEqual(['web_search', 'web_fetch', 'mcp_test_lookup', 'search_knowledge', 'skill_run'].filter(isVisibleTool), ['search_knowledge', 'skill_run'])
  assert.deepEqual([{ type: 'mcp' }, { type: 'kb' }, { type: 'skill' }].filter(isVisibleMention).map(item => item.type), ['kb', 'skill'])
  assert.deepEqual([{ chunk_type: 'web_search' }, { chunk_type: 'text' }].filter(isVisibleReference).map(ref => ref.chunk_type), ['text'])
})
