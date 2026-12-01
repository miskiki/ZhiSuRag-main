import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const defaultsSource = readFileSync(new URL('./KnowledgeBaseDefaults.vue', import.meta.url), 'utf8')
const settingsSource = readFileSync(new URL('./SystemSettings.vue', import.meta.url), 'utf8')
const settingsPageSource = readFileSync(new URL('../settings/Settings.vue', import.meta.url), 'utf8')

test('platform defaults use the audited system setting and only offer active shared models', () => {
  assert.match(defaultsSource, /knowledgebase\.default_template/)
  assert.match(defaultsSource, /model\.is_builtin && model\.status === 'active'/)
  assert.match(defaultsSource, /const payload = JSON\.stringify\(defaults\.value\)/)
  assert.match(defaultsSource, /updateSystemSetting\(SETTING_KEY, payload\)/)
})

test('uses the existing typed parser controls and one default graph switch', () => {
  assert.match(defaultsSource, /<KBParserSettings/)
  assert.doesNotMatch(defaultsSource, /parserRulesText/)
  assert.match(defaultsSource, /v-model="graphEnabled"/)
  assert.match(defaultsSource, /extract_config\.enabled = enabled/)
})

test('workspace resource instances remain controlled by workspace defaults', () => {
  assert.match(defaultsSource, /resourceNote/)
  assert.doesNotMatch(defaultsSource, /vector_store_id|storage_backend_id/)
})

test('platform defaults do not appear in the generic free-form settings list', () => {
  assert.match(settingsSource, /item\.key !== 'knowledgebase\.default_template'/)
})

test('knowledge base defaults are registered as a system-administrator settings section', () => {
  assert.match(settingsPageSource, /key: 'knowledgebase-defaults', icon: 'setting', label: t\('knowledgeBaseDefaults\.title'\)/)
  assert.match(settingsPageSource, /if \(SYSTEM_ADMIN_SECTIONS\.has\(key\)\) \{\s*return authStore\.isSystemAdmin/s)
})
