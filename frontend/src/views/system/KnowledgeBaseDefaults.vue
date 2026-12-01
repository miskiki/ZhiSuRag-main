<template>
  <div class="kb-defaults">
    <header class="kb-defaults__header">
      <div>
        <h2>{{ t('knowledgeBaseDefaults.title') }}</h2>
        <p>{{ t('knowledgeBaseDefaults.description') }}</p>
      </div>
      <t-button theme="primary" :loading="saving" :disabled="loading || !loaded" @click="save">
        {{ saving ? t('knowledgeBaseDefaults.saving') : t('knowledgeBaseDefaults.save') }}
      </t-button>
    </header>

    <t-alert theme="info" :message="t('knowledgeBaseDefaults.resourceNote')" />
    <t-alert v-if="error" theme="error" :message="error" />

    <div v-if="loading" class="kb-defaults__loading">{{ t('knowledgeBaseDefaults.loading') }}</div>
    <t-tabs v-else v-model="activeType" class="kb-defaults__tabs">
      <t-tab-panel value="document" :label="t('knowledgeBaseDefaults.document')">
        <div class="kb-defaults__panel">
          <section>
            <h3>{{ t('knowledgeBaseDefaults.models') }}</h3>
            <div class="kb-defaults__grid">
              <label>{{ t('knowledgeBaseDefaults.summaryModel') }}
                <t-select v-model="defaults.document.summary_model_id" clearable :placeholder="t('knowledgeBaseDefaults.useWorkspaceDefault')">
                  <t-option value="" :label="t('knowledgeBaseDefaults.useWorkspaceDefault')" />
                  <t-option v-for="model in modelsOf('KnowledgeQA')" :key="model.id" :value="model.id" :label="modelLabel(model)" />
                </t-select>
              </label>
              <label>{{ t('knowledgeBaseDefaults.embeddingModel') }}
                <t-select v-model="defaults.document.embedding_model_id" clearable :placeholder="t('knowledgeBaseDefaults.useWorkspaceDefault')">
                  <t-option value="" :label="t('knowledgeBaseDefaults.useWorkspaceDefault')" />
                  <t-option v-for="model in modelsOf('Embedding')" :key="model.id" :value="model.id" :label="modelLabel(model)" />
                </t-select>
              </label>
            </div>
          </section>

          <section>
            <h3>{{ t('knowledgeBaseDefaults.indexing') }}</h3>
            <div class="kb-defaults__switches">
              <label><span>{{ t('knowledgeBaseDefaults.vectorIndex') }}</span><t-switch v-model="defaults.document.indexing_strategy.vector_enabled" /></label>
              <label><span>{{ t('knowledgeBaseDefaults.keywordIndex') }}</span><t-switch v-model="defaults.document.indexing_strategy.keyword_enabled" /></label>
              <label><span>{{ t('knowledgeBaseDefaults.wikiIndex') }}</span><t-switch v-model="defaults.document.indexing_strategy.wiki_enabled" /></label>
              <label><span>{{ t('knowledgeBaseDefaults.graphIndex') }}</span><t-switch v-model="defaults.document.indexing_strategy.graph_enabled" /></label>
            </div>
          </section>

          <section>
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
            <label class="kb-defaults__field">{{ t('knowledgeBaseDefaults.parserRules') }}
              <t-textarea v-model="parserRulesText" :autosize="{ minRows: 3, maxRows: 8 }" placeholder='[{"file_types":["pdf"],"engine":"builtin"}]' />
            </label>
          </section>

          <section>
            <h3>{{ t('knowledgeBaseDefaults.multimodal') }}</h3>
            <label>{{ t('knowledgeBaseDefaults.imageProcessingModel') }}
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

          <section>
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
            <label class="kb-defaults__check"><t-checkbox v-model="defaults.document.extract_config.enabled" />{{ t('knowledgeBaseDefaults.enableGraphExtraction') }}</label>
            <label class="kb-defaults__field">{{ t('knowledgeBaseDefaults.graphPrompt') }}
              <t-textarea v-model="defaults.document.extract_config.text" :autosize="{ minRows: 2, maxRows: 6 }" />
            </label>
            <label class="kb-defaults__field">{{ t('knowledgeBaseDefaults.graphInstructions') }}
              <t-textarea v-model="defaults.document.extract_config.custom_instructions" :autosize="{ minRows: 2, maxRows: 6 }" />
            </label>
            <label class="kb-defaults__check"><t-checkbox v-model="defaults.document.question_generation_config.enabled" />{{ t('knowledgeBaseDefaults.questionGeneration') }}</label>
            <label>{{ t('knowledgeBaseDefaults.questionCount') }}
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
      </t-tab-panel>

      <t-tab-panel value="faq" :label="t('knowledgeBaseDefaults.faq')">
        <div class="kb-defaults__panel">
          <section>
            <h3>{{ t('knowledgeBaseDefaults.models') }}</h3>
            <div class="kb-defaults__grid">
              <label>{{ t('knowledgeBaseDefaults.summaryModel') }}
                <t-select v-model="defaults.faq.summary_model_id" clearable :placeholder="t('knowledgeBaseDefaults.useWorkspaceDefault')">
                  <t-option value="" :label="t('knowledgeBaseDefaults.useWorkspaceDefault')" />
                  <t-option v-for="model in modelsOf('KnowledgeQA')" :key="model.id" :value="model.id" :label="modelLabel(model)" />
                </t-select>
              </label>
              <label>{{ t('knowledgeBaseDefaults.embeddingModel') }}
                <t-select v-model="defaults.faq.embedding_model_id" clearable :placeholder="t('knowledgeBaseDefaults.useWorkspaceDefault')">
                  <t-option value="" :label="t('knowledgeBaseDefaults.useWorkspaceDefault')" />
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
      </t-tab-panel>
    </t-tabs>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { MessagePlugin } from 'tdesign-vue-next'
import { listModels, type ModelConfig } from '@/api/model'
import { getSystemSetting, updateSystemSetting } from '@/api/system'
import { useI18n } from 'vue-i18n'

const SETTING_KEY = 'knowledgebase.default_template'
const { t } = useI18n()
const loading = ref(true)
const saving = ref(false)
const loaded = ref(false)
const error = ref('')
const activeType = ref('document')
const models = ref<ModelConfig[]>([])
const parserRulesText = ref('[]')

const createDocumentDefaults = () => ({
  summary_model_id: '',
  embedding_model_id: '',
  chunking_config: {
    chunk_size: 512, chunk_overlap: 80, enable_parent_child: true,
    parser_engine_rules: [] as unknown[], strategy: 'legacy', token_limit: 0,
    table_metadata_instructions: '',
  },
  image_processing_config: { model_id: '' },
  vlm_config: { enabled: false, model_id: '', description_language: '', custom_instructions: '' },
  asr_config: { enabled: false, model_id: '', language: '' },
  extract_config: { enabled: false, text: '', tags: [] as string[], nodes: [] as unknown[], relations: [] as unknown[], custom_instructions: '' },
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

function mergeObject<T extends Record<string, any>>(base: T, source: Record<string, any>): T {
  const merged: Record<string, any> = { ...base }
  for (const [key, value] of Object.entries(source || {})) {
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
    parserRulesText.value = JSON.stringify(defaults.value.document.chunking_config.parser_engine_rules || [], null, 2)
    models.value = availableModels
    loaded.value = true
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('knowledgeBaseDefaults.loadFailed')
  } finally {
    loading.value = false
  }
}

async function save() {
  saving.value = true
  error.value = ''
  try {
    const parserRules = JSON.parse(parserRulesText.value || '[]')
    if (!Array.isArray(parserRules)) throw new Error(t('knowledgeBaseDefaults.parserRulesInvalid'))
    defaults.value.document.chunking_config.parser_engine_rules = parserRules
    await updateSystemSetting(SETTING_KEY, JSON.stringify(defaults.value))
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
.kb-defaults { display: grid; gap: 18px; color: var(--td-text-color-primary); }
.kb-defaults__header { display: flex; align-items: flex-start; justify-content: space-between; gap: 20px; }
.kb-defaults__header h2 { margin: 0; font-size: 20px; font-weight: 600; }
.kb-defaults__header p { margin: 6px 0 0; color: var(--td-text-color-secondary); font-size: 13px; }
.kb-defaults__loading { padding: 36px 0; text-align: center; color: var(--td-text-color-secondary); }
.kb-defaults__panel { display: grid; gap: 18px; padding: 18px 0; }
.kb-defaults section { display: grid; gap: 14px; padding: 18px; border: 1px solid var(--td-component-border); border-radius: 8px; }
.kb-defaults section h3 { margin: 0; font-size: 15px; font-weight: 600; }
.kb-defaults__grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
.kb-defaults__grid label, .kb-defaults__field { display: grid; gap: 8px; color: var(--td-text-color-secondary); font-size: 13px; }
.kb-defaults__switches { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px 20px; }
.kb-defaults__switches label, .kb-defaults__check { display: flex; align-items: center; gap: 10px; color: var(--td-text-color-primary); font-size: 13px; }
.kb-defaults__switches label { justify-content: space-between; }
@media (max-width: 760px) { .kb-defaults__grid, .kb-defaults__switches { grid-template-columns: 1fr; } }
</style>
