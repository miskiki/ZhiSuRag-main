<template>
  <div class="kb-defaults">
    <header class="section-header">
      <h2>{{ t('knowledgeBaseDefaults.title') }}</h2>
      <p class="section-description">{{ t('knowledgeBaseDefaults.description') }}</p>
    </header>

    <t-alert v-if="error" theme="error" :message="error" />

    <div v-if="loading" class="kb-defaults__loading"><t-loading :text="t('knowledgeBaseDefaults.loading')" /></div>
    <t-button v-else-if="!loaded" variant="outline" @click="load">{{ t('knowledgeBaseDefaults.retry') }}</t-button>
    <template v-else>
      <div class="kb-defaults__toolbar">
        <t-radio-group v-model="activeType" :aria-label="t('knowledgeBaseDefaults.title')">
          <t-radio-button value="document">{{ t('knowledgeBaseDefaults.document') }}</t-radio-button>
          <t-radio-button value="faq">{{ t('knowledgeBaseDefaults.faq') }}</t-radio-button>
        </t-radio-group>
      </div>
      <template v-if="activeType === 'document'">
        <t-tabs v-model="activeSection" class="kb-defaults__tabs">
          <t-tab-panel v-for="tab in documentSections" :key="tab" :value="tab" :label="t(`knowledgeBaseDefaults.${tab}`)" />
        </t-tabs>
        <div class="settings-group">
          <section v-if="activeSection === 'models'">
            <h3>{{ t('knowledgeBaseDefaults.models') }}</h3>
            <div class="kb-defaults__grid">
              <label>{{ t('knowledgeBaseDefaults.summaryModel') }}
                <t-select v-model="defaults.document.summary_model_id" clearable :placeholder="t('knowledgeBaseDefaults.followGlobalModel')">
                  <t-option value="" :label="t('knowledgeBaseDefaults.followGlobalModel')" />
                  <t-option v-for="model in modelsOf('KnowledgeQA')" :key="model.id" :value="model.id" :label="modelLabel(model)" />
                </t-select>
              </label>
              <label>{{ t('knowledgeBaseDefaults.embeddingModel') }}
                <t-select v-model="defaults.document.embedding_model_id" clearable :placeholder="t('knowledgeBaseDefaults.followGlobalModel')">
                  <t-option value="" :label="t('knowledgeBaseDefaults.followGlobalModel')" />
                  <t-option v-for="model in modelsOf('Embedding')" :key="model.id" :value="model.id" :label="modelLabel(model)" />
                </t-select>
              </label>
            </div>
            <p class="settings-note"><t-icon name="info-circle" />{{ t('knowledgeBaseDefaults.resourceNote') }}</p>
          </section>

          <section v-else-if="activeSection === 'indexing'">
            <h3>{{ t('knowledgeBaseDefaults.indexing') }}</h3>
            <div class="kb-defaults__switches">
              <label :class="{ 'is-on': defaults.document.indexing_strategy.vector_enabled }"><i class="kb-defaults__dot" /><span>{{ t('knowledgeBaseDefaults.vectorIndex') }}</span><t-switch v-model="defaults.document.indexing_strategy.vector_enabled" /></label>
              <label :class="{ 'is-on': defaults.document.indexing_strategy.keyword_enabled }"><i class="kb-defaults__dot" /><span>{{ t('knowledgeBaseDefaults.keywordIndex') }}</span><t-switch v-model="defaults.document.indexing_strategy.keyword_enabled" /></label>
              <label :class="{ 'is-on': defaults.document.indexing_strategy.wiki_enabled }"><i class="kb-defaults__dot" /><span>{{ t('knowledgeBaseDefaults.wikiIndex') }}</span><t-switch v-model="defaults.document.indexing_strategy.wiki_enabled" /></label>
              <label :class="{ 'is-on': graphEnabled }"><i class="kb-defaults__dot" /><span>{{ t('knowledgeBaseDefaults.graphIndex') }}</span>
                <t-switch v-model="graphEnabled" :disabled="!graphAvailable && !graphEnabled" />
              </label>
            </div>
            <p class="settings-note">
              <t-icon name="info-circle" />
              {{ graphAvailable ? t('knowledgeBaseDefaults.graphDefaultNote', { engine: graphEngine }) : t('graphSettings.disabledWarning') }}
            </p>
            <GraphSettings
              v-if="graphEnabled && graphAvailable"
              :graph-extract="graphExtract"
              :model-id="defaults.document.summary_model_id"
              embedded
              hide-enable-switch
              @update:graph-extract="updateGraphExtract"
            />
          </section>

          <section v-else-if="activeSection === 'chunking'">
            <h3>{{ t('knowledgeBaseDefaults.chunking') }}</h3>
            <div class="kb-defaults__grid">
              <label>{{ t('knowledgeBaseDefaults.chunkSize') }}
                <t-input-number v-model="defaults.document.chunking_config.chunk_size" :min="0" :max="100000" />
              </label>
              <label>{{ t('knowledgeBaseDefaults.chunkOverlap') }}
                <t-input-number v-model="defaults.document.chunking_config.chunk_overlap" :min="0" :max="100000" />
              </label>
              <label>{{ t('knowledgeBaseDefaults.chunkStrategy') }}
                <t-select v-model="defaults.document.chunking_config.strategy" clearable>
                  <t-option value="legacy" label="legacy" />
                  <t-option value="auto" label="auto" />
                  <t-option value="heading" label="heading" />
                  <t-option value="heuristic" label="heuristic" />
                  <t-option value="recursive" label="recursive" />
                </t-select>
              </label>
              <label>{{ t('knowledgeBaseDefaults.tokenLimit') }}
                <t-input-number v-model="defaults.document.chunking_config.token_limit" :min="0" :max="1000000" />
              </label>
            </div>
            <label class="kb-defaults__check"><t-checkbox v-model="defaults.document.chunking_config.enable_parent_child" />{{ t('knowledgeBaseDefaults.parentChild') }}</label>
            <KBParserSettings
              :parser-engine-rules="defaults.document.chunking_config.parser_engine_rules"
              :use-unset-default="true"
              embedded
              @update:parser-engine-rules="defaults.document.chunking_config.parser_engine_rules = $event"
            />
          </section>

          <section v-else-if="activeSection === 'multimodal'">
            <h3>{{ t('knowledgeBaseDefaults.multimodal') }}</h3>
            <label class="kb-defaults__field">{{ t('knowledgeBaseDefaults.imageProcessingModel') }}
              <t-select v-model="defaults.document.image_processing_config.model_id" clearable :placeholder="t('knowledgeBaseDefaults.useWorkspaceDefault')">
                <t-option value="" :label="t('knowledgeBaseDefaults.useWorkspaceDefault')" />
                <t-option v-for="model in modelsOf('VLLM')" :key="model.id" :value="model.id" :label="modelLabel(model)" />
              </t-select>
            </label>
            <label class="kb-defaults__check"><t-checkbox v-model="defaults.document.vlm_config.enabled" />{{ t('knowledgeBaseDefaults.enableMultimodal') }}</label>
            <div class="kb-defaults__grid">
              <label>{{ t('knowledgeBaseDefaults.vlmModel') }}
                <t-select v-model="defaults.document.vlm_config.model_id" clearable :placeholder="t('knowledgeBaseDefaults.useWorkspaceDefault')">
                  <t-option value="" :label="t('knowledgeBaseDefaults.useWorkspaceDefault')" />
                  <t-option v-for="model in modelsOf('VLLM')" :key="model.id" :value="model.id" :label="modelLabel(model)" />
                </t-select>
              </label>
              <label>{{ t('knowledgeBaseDefaults.descriptionLanguage') }}
                <t-input v-model="defaults.document.vlm_config.description_language" />
              </label>
            </div>
            <label class="kb-defaults__field">{{ t('knowledgeBaseDefaults.customInstructions') }}
              <t-textarea v-model="defaults.document.vlm_config.custom_instructions" :autosize="{ minRows: 2, maxRows: 6 }" />
            </label>
            <label class="kb-defaults__check"><t-checkbox v-model="defaults.document.asr_config.enabled" />{{ t('knowledgeBaseDefaults.enableAsr') }}</label>
            <div class="kb-defaults__grid">
              <label>{{ t('knowledgeBaseDefaults.asrModel') }}
                <t-select v-model="defaults.document.asr_config.model_id" clearable :placeholder="t('knowledgeBaseDefaults.useWorkspaceDefault')">
                  <t-option value="" :label="t('knowledgeBaseDefaults.useWorkspaceDefault')" />
                  <t-option v-for="model in modelsOf('ASR')" :key="model.id" :value="model.id" :label="modelLabel(model)" />
                </t-select>
              </label>
              <label>{{ t('knowledgeBaseDefaults.asrLanguage') }}<t-input v-model="defaults.document.asr_config.language" /></label>
            </div>
          </section>

          <section v-else>
            <h3>{{ t('knowledgeBaseDefaults.advanced') }}</h3>
            <div class="kb-defaults__grid">
              <label>{{ t('knowledgeBaseDefaults.wikiModel') }}
                <t-select v-model="defaults.document.wiki_config.synthesis_model_id" clearable :placeholder="t('knowledgeBaseDefaults.useWorkspaceDefault')">
                  <t-option value="" :label="t('knowledgeBaseDefaults.useWorkspaceDefault')" />
                  <t-option v-for="model in modelsOf('KnowledgeQA')" :key="model.id" :value="model.id" :label="modelLabel(model)" />
                </t-select>
              </label>
              <label>{{ t('knowledgeBaseDefaults.wikiMaxPages') }}
                <t-input-number v-model="defaults.document.wiki_config.max_pages_per_ingest" :min="0" :max="1000" />
              </label>
            </div>
            <label class="kb-defaults__field">{{ t('knowledgeBaseDefaults.wikiInstructions') }}
              <t-textarea v-model="defaults.document.wiki_config.content_instructions" :autosize="{ minRows: 2, maxRows: 6 }" />
            </label>
            <label class="kb-defaults__check"><t-checkbox v-model="defaults.document.question_generation_config.enabled" />{{ t('knowledgeBaseDefaults.questionGeneration') }}</label>
            <label class="kb-defaults__field">{{ t('knowledgeBaseDefaults.questionCount') }}
              <t-input-number v-model="defaults.document.question_generation_config.question_count" :min="1" :max="10" />
            </label>
            <label class="kb-defaults__field">{{ t('knowledgeBaseDefaults.questionInstructions') }}
              <t-textarea v-model="defaults.document.question_generation_config.custom_instructions" :autosize="{ minRows: 2, maxRows: 6 }" />
            </label>
            <label class="kb-defaults__check"><t-checkbox v-model="defaults.document.auto_tag_config.enabled" />{{ t('knowledgeBaseDefaults.autoTag') }}</label>
            <div class="kb-defaults__grid">
              <label>{{ t('knowledgeBaseDefaults.autoTagModel') }}
                <t-select v-model="defaults.document.auto_tag_config.model_id" clearable :placeholder="t('knowledgeBaseDefaults.useWorkspaceDefault')">
                  <t-option value="" :label="t('knowledgeBaseDefaults.useWorkspaceDefault')" />
                  <t-option v-for="model in modelsOf('KnowledgeQA')" :key="model.id" :value="model.id" :label="modelLabel(model)" />
                </t-select>
              </label>
              <label>{{ t('knowledgeBaseDefaults.maxTags') }}
                <t-input-number v-model="defaults.document.auto_tag_config.max_tags" :min="1" :max="10" />
              </label>
            </div>
            <label class="kb-defaults__field">{{ t('knowledgeBaseDefaults.tableInstructions') }}
              <t-textarea v-model="defaults.document.chunking_config.table_metadata_instructions" :autosize="{ minRows: 2, maxRows: 6 }" />
            </label>
          </section>
        </div>
      </template>

      <div v-else class="settings-group">
          <section>
            <h3>{{ t('knowledgeBaseDefaults.models') }}</h3>
            <div class="kb-defaults__grid">
              <label>{{ t('knowledgeBaseDefaults.summaryModel') }}
                <t-select v-model="defaults.faq.summary_model_id" clearable :placeholder="t('knowledgeBaseDefaults.followGlobalModel')">
                  <t-option value="" :label="t('knowledgeBaseDefaults.followGlobalModel')" />
                  <t-option v-for="model in modelsOf('KnowledgeQA')" :key="model.id" :value="model.id" :label="modelLabel(model)" />
                </t-select>
              </label>
              <label>{{ t('knowledgeBaseDefaults.embeddingModel') }}
                <t-select v-model="defaults.faq.embedding_model_id" clearable :placeholder="t('knowledgeBaseDefaults.followGlobalModel')">
                  <t-option value="" :label="t('knowledgeBaseDefaults.followGlobalModel')" />
                  <t-option v-for="model in modelsOf('Embedding')" :key="model.id" :value="model.id" :label="modelLabel(model)" />
                </t-select>
              </label>
            </div>
          </section>
          <section>
            <h3>{{ t('knowledgeBaseDefaults.faqIndexing') }}</h3>
            <div class="kb-defaults__grid">
              <label>{{ t('knowledgeBaseDefaults.faqIndexMode') }}
                <t-select v-model="defaults.faq.faq_config.index_mode">
                  <t-option value="question_only" :label="t('knowledgeBaseDefaults.questionOnly')" />
                  <t-option value="question_answer" :label="t('knowledgeBaseDefaults.questionAndAnswer')" />
                </t-select>
              </label>
              <label>{{ t('knowledgeBaseDefaults.faqQuestionIndexMode') }}
                <t-select v-model="defaults.faq.faq_config.question_index_mode">
                  <t-option value="combined" :label="t('knowledgeBaseDefaults.combined')" />
                  <t-option value="separate" :label="t('knowledgeBaseDefaults.separate')" />
                </t-select>
              </label>
            </div>
          </section>
      </div>
      <footer class="kb-defaults__actions">
        <t-button theme="primary" :loading="saving" :disabled="!dirty" @click="save">
          {{ t('knowledgeBaseDefaults.save') }}
        </t-button>
      </footer>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { MessagePlugin } from 'tdesign-vue-next'
import { listModels, type ModelConfig } from '@/api/model'
import { getSystemSetting, updateSystemSetting } from '@/api/system'
import { useI18n } from 'vue-i18n'
import type { Node, Relation } from '@/api/initialization'
import { useEditorResourcesStore } from '@/stores/editorResources'
import GraphSettings from '../knowledge/settings/GraphSettings.vue'
import KBParserSettings, { type ParserEngineRule } from '../knowledge/settings/KBParserSettings.vue'

const SETTING_KEY = 'knowledgebase.default_template'
const { t } = useI18n()
const loading = ref(true)
const saving = ref(false)
const loaded = ref(false)
const error = ref('')
const activeType = ref('document')
const documentSections = ['models', 'indexing', 'chunking', 'multimodal', 'advanced'] as const
const activeSection = ref<(typeof documentSections)[number]>('models')
const models = ref<ModelConfig[]>([])
const editorResources = useEditorResourcesStore()
const graphEngine = computed(() => editorResources.systemInfo?.graph_database_engine || '')
const graphAvailable = computed(() => !!graphEngine.value && graphEngine.value !== 'Not Enabled')
const snapshot = ref('')

const createDocumentDefaults = () => ({
  summary_model_id: '',
  embedding_model_id: '',
  chunking_config: {
    chunk_size: 512, chunk_overlap: 80, enable_parent_child: true,
    parser_engine_rules: [] as ParserEngineRule[], strategy: 'legacy', token_limit: 0,
    table_metadata_instructions: '',
  },
  image_processing_config: { model_id: '' },
  vlm_config: { enabled: false, model_id: '', description_language: '', custom_instructions: '' },
  asr_config: { enabled: false, model_id: '', language: '' },
  extract_config: { enabled: false, text: '', tags: [] as string[], nodes: [] as Node[], relations: [] as Relation[], custom_instructions: '' },
  question_generation_config: { enabled: false, question_count: 3, custom_instructions: '' },
  auto_tag_config: { enabled: false, model_id: '', max_tags: 3, skip_if_tagged: true },
  wiki_config: { synthesis_model_id: '', max_pages_per_ingest: 0, extraction_granularity: 'standard', content_instructions: '', extraction_instructions: '' },
  indexing_strategy: { vector_enabled: true, keyword_enabled: true, wiki_enabled: false, graph_enabled: false },
})

const createFaqDefaults = () => ({
  summary_model_id: '',
  embedding_model_id: '',
  faq_config: { index_mode: 'question_answer', question_index_mode: 'combined' },
})

const defaults = ref({ document: createDocumentDefaults(), faq: createFaqDefaults() })
const dirty = computed(() => JSON.stringify(defaults.value) !== snapshot.value)
const graphEnabled = computed({
  get: () => defaults.value.document.indexing_strategy.graph_enabled,
  set: (enabled: boolean) => {
    defaults.value.document.indexing_strategy.graph_enabled = enabled
    defaults.value.document.extract_config.enabled = enabled
  },
})
const graphExtract = computed(() => {
  const { custom_instructions, ...extract } = defaults.value.document.extract_config
  return { ...extract, customInstructions: custom_instructions }
})

function updateGraphExtract({ customInstructions, ...extract }: Omit<typeof graphExtract.value, 'customInstructions'> & { customInstructions?: string }) {
  defaults.value.document.extract_config = { ...extract, enabled: graphEnabled.value, custom_instructions: customInstructions || '' }
}

function mergeObject<T extends Record<string, any>>(base: T, source: Record<string, any>): T {
  const merged: Record<string, any> = { ...base }
  for (const [key, value] of Object.entries(source || {})) {
    if (value == null && key in base) continue
    if (value && typeof value === 'object' && !Array.isArray(value) && merged[key] && typeof merged[key] === 'object') {
      merged[key] = mergeObject(merged[key], value)
    } else {
      merged[key] = value
    }
  }
  return merged as T
}

const modelsOf = (type: ModelConfig['type']) =>
  models.value.filter((model) => model.type === type && model.is_builtin && model.status === 'active')

function modelLabel(model: ModelConfig) {
  return model.display_name || model.name || model.id || ''
}

async function load() {
  loading.value = true
  loaded.value = false
  error.value = ''
  void editorResources.ensureSystemInfo().catch(() => {})
  try {
    const [setting, availableModels] = await Promise.all([
      getSystemSetting(SETTING_KEY),
      listModels(),
    ])
    const stored = typeof setting.value === 'string' && setting.value.trim()
      ? JSON.parse(setting.value)
      : {}
    defaults.value = {
      document: mergeObject(createDocumentDefaults(), stored.document || {}),
      faq: mergeObject(createFaqDefaults(), stored.faq || {}),
    }
    graphEnabled.value = graphEnabled.value || defaults.value.document.extract_config.enabled
    snapshot.value = JSON.stringify(defaults.value)
    models.value = availableModels
    loaded.value = true
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('knowledgeBaseDefaults.loadFailed')
  } finally {
    loading.value = false
  }
}

async function save() {
  if (saving.value || !loaded.value || !dirty.value) return
  saving.value = true
  error.value = ''
  try {
    const payload = JSON.stringify(defaults.value)
    await updateSystemSetting(SETTING_KEY, payload)
    snapshot.value = payload
    MessagePlugin.success(t('knowledgeBaseDefaults.saved'))
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('knowledgeBaseDefaults.saveFailed')
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.kb-defaults { display: grid; gap: 16px; min-width: 0; color: var(--td-text-color-primary); }
.section-header h2 { margin: 0; font-size: 20px; font-weight: 600; }
.section-description { margin: 6px 0 0; color: var(--td-text-color-secondary); font-size: 13px; line-height: 1.6; }
.kb-defaults__toolbar { display: flex; align-items: center; }
.kb-defaults__loading { padding: 36px 0; text-align: center; color: var(--td-text-color-secondary); }
.settings-group { min-width: 0; border: 1px solid var(--td-component-stroke); border-radius: 8px; background: var(--td-bg-color-container); }
.settings-group section { display: grid; gap: 16px; padding: 18px; }
.settings-group section + section { border-top: 1px solid var(--td-component-stroke); }
.settings-group h3 { margin: 0; font-size: 15px; font-weight: 600; }
.kb-defaults__grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
.kb-defaults__grid label, .kb-defaults__field { display: grid; gap: 8px; color: var(--td-text-color-primary); font-size: 13px; min-width: 0; }
.kb-defaults__switches { display: grid; }
.kb-defaults__switches label, .kb-defaults__check { display: flex; align-items: center; gap: 10px; color: var(--td-text-color-primary); font-size: 13px; }
.kb-defaults__switches label { justify-content: space-between; padding: 12px 0; border-bottom: 1px solid var(--td-component-stroke); }
/* 索引开关的彩色状态提示：绿点=已开启，灰点=关闭，与新建知识库弹窗保持同一套颜色语义 */
.kb-defaults__switches label > span { margin-right: auto; }
.kb-defaults__dot { width: 8px; height: 8px; border-radius: 50%; background: #c6c9ce; flex-shrink: 0; }
.kb-defaults__switches label.is-on .kb-defaults__dot { background: #2ba471; }
.kb-defaults__switches label.is-on > span { color: #237b57; font-weight: 500; }
.kb-defaults__switches :deep(.t-switch.t-is-checked) { background-color: #2ba471; border-color: #2ba471; }
.settings-note { display: flex; align-items: baseline; gap: 8px; margin: 0; color: var(--td-text-color-secondary); font-size: 13px; line-height: 1.6; }
.kb-defaults__actions { position: sticky; bottom: 0; z-index: 2; display: flex; justify-content: flex-end; padding: 12px 0; background: var(--td-bg-color-container); border-top: 1px solid var(--td-component-stroke); }
@media (max-width: 760px) { .kb-defaults__grid { grid-template-columns: 1fr; } }
</style>
