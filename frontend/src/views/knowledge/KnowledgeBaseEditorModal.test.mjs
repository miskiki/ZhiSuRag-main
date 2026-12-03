import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const source = readFileSync(new URL('./KnowledgeBaseEditorModal.vue', import.meta.url), 'utf8')

test('editing a knowledge base closes the editor after a successful save', () => {
  assert.match(source, /emit\('success', kbId\)\s*handleClose\(\)/)
})

test('the first successful create stays open for follow-up configuration', () => {
  const createBranch = source.match(
    /if \(editorMode\.value === 'create'\) \{([\s\S]*?)^\s{4}\} else \{/m
  )?.[1]

  assert.ok(createBranch, 'expected to find the create branch')
  assert.doesNotMatch(createBranch, /handleClose\(\)/)
  assert.match(createBranch, /savedKbId\.value = createdKbId/)
})

test('save button labels distinguish create from save-and-close', () => {
  assert.match(
    source,
    /const saveButtonLabel = computed\(\(\) =>\s*editorMode\.value === 'create'\s*\? t\('knowledgeEditor\.buttons\.create'\)\s*: t\('knowledgeEditor\.buttons\.saveAndClose'\)\s*\)/
  )
})

test('shows a post-create hint after the first successful save', () => {
  assert.match(source, /const isPostCreateSession = computed\(\(\) => !!savedKbId\.value\)/)
  assert.match(source, /settings-footer-note/)
  assert.match(source, /knowledgeEditor\.postCreateHint\.followUpDesc/)
})

test('only system administrators can access technical knowledge-base settings', () => {
  assert.match(source, /const canManageTechnicalSettings = computed\(\(\) => authStore\.isSystemAdmin\)/)
  assert.doesNotMatch(source, /const canManageTechnicalSettings = computed\(\(\) => authStore\.hasRole\('admin'\)\)/)
  assert.match(source, /\['basic', 'share', 'activity'\]/)
  assert.doesNotMatch(source, /\['basic', 'graph', 'share', 'activity'\]/)
})

test('non-system administrators can submit a graph choice with basic metadata', () => {
  const createBranch = source.match(
    /if \(editorMode\.value === 'create'\) \{([\s\S]*?)^\s{4}\} else \{/m
  )?.[1]
  assert.ok(createBranch, 'expected to find the create branch')
  assert.match(createBranch, /\.\.\.basic,\s*type: data\.type,\s*graph_enabled:/)
  assert.doesNotMatch(createBranch, /graph_config: graph/)
  assert.match(source, /await updateKnowledgeBase\(kbId, \{\s*\.\.\.basic,\s*graph_enabled:/)
  assert.match(source, /const canManageDataSources = computed\(\(\) => authStore\.hasRole\('admin'\)\)/)
})

test('checks graph availability when the editor opens for every role', () => {
  const opening = source.match(/watch\(\(\) => props\.visible, async \(newVal\) => \{\s*if \(newVal\) \{([\s\S]*?)if \(canManageTechnicalSettings\.value\)/)?.[1]
  assert.match(opening || '', /editorResources\.ensureSystemInfo\(\)/)
})

test('wiki and graph are switches, default off, and wiki turns graph on', () => {
  // Normal users get the same switches as administrators — no three-way select.
  assert.doesNotMatch(source, /wikiPreference/)
  assert.doesNotMatch(source, /graphPreference/)
  assert.match(source, /wikiEnabled: false,/)
  assert.match(source, /graphEnabled: false,/)
  assert.match(
    source,
    /const onWikiSwitchChange = \(value: unknown\) => \{[\s\S]*?if \(value !== true\) return[\s\S]*?setGraphEnabled\(true\)/,
  )
  assert.match(source, /graph_enabled: isFAQ\.value \? undefined : !!data\.indexingStrategy\?\.graphEnabled/)
  assert.match(source, /wiki_enabled: isFAQ\.value \? undefined : !!data\.indexingStrategy\?\.wikiEnabled/)
})
