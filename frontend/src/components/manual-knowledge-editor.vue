<script setup lang="ts">
import { ref, reactive, computed, watch, nextTick } from 'vue'
import type { ReportSource } from '@/types/report'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import MarkdownEditor from '@/components/markdown/MarkdownEditor.vue'
import { MessagePlugin } from 'tdesign-vue-next'
import { useUIStore } from '@/stores/ui'
import {
  listKnowledgeBases,
  getKnowledgeDetails,
  getKnowledgeBaseById,
  createManualKnowledge,
  updateManualKnowledge,
} from '@/api/knowledge-base'
import { useUploadConfirmStore } from '@/stores/uploadConfirm'
import { useOrganizationStore } from '@/stores/organization'
import type { KnowledgeProcessOverrides } from '@/types/knowledgeProcess'
import { useI18n } from 'vue-i18n'

interface KnowledgeBaseOption {
  label: string
  value: string
}

interface KnowledgeDetailResponse {
  id: string
  knowledge_base_id: string
  title?: string
  file_name?: string
  metadata?: any
  parse_status?: string
  tags?: Array<{ id: string }>
}

type ManualStatus = 'draft' | 'publish'

/** Derive editor status from metadata + parse_status (parse pipeline wins when indexed or in flight). */
const resolveManualKnowledgeStatus = (
  metaStatus: ManualStatus | undefined,
  parseStatus?: string,
): ManualStatus => {
  if (!parseStatus || parseStatus === 'draft') {
    return metaStatus === 'publish' ? 'publish' : 'draft'
  }
  if (
    parseStatus === 'completed' ||
    parseStatus === 'pending' ||
    parseStatus === 'processing' ||
    parseStatus === 'finalizing'
  ) {
    return 'publish'
  }
  return metaStatus === 'publish' ? 'publish' : 'draft'
}

const uiStore = useUIStore()
const uploadConfirmStore = useUploadConfirmStore()
const organizationStore = useOrganizationStore()
const { t } = useI18n()

const visible = computed({
  get: () => uiStore.manualEditorVisible,
  set: (val: boolean) => {
    if (!val) {
      handleClose()
    }
  },
})

const mode = computed(() => uiStore.manualEditorMode)
const knowledgeId = computed(() => uiStore.manualEditorKnowledgeId)
const currentKnowledgeId = ref<string | null>(null)
const manualTagIds = ref<string[]>([])

const form = reactive({
  kbId: '' as string,
  title: '',
  content: '',
  status: 'draft' as ManualStatus,
})

const initialLoaded = ref(false)
const kbOptions = ref<KnowledgeBaseOption[]>([])
const kbLoading = ref(false)
const contentLoading = ref(false)
const saving = ref(false)
const savingAction = ref<ManualStatus>('draft')
const lastUpdatedAt = ref<string>('')

const markdownEditor = ref<InstanceType<typeof MarkdownEditor>>()

const kbDisabled = computed(() => mode.value === 'edit' && !!form.kbId)

const dialogTitle = computed(() =>
  mode.value === 'edit' ? t('manualEditor.title.edit') : t('manualEditor.title.create'),
)

const lastUpdatedText = computed(() =>
  lastUpdatedAt.value ? t('manualEditor.status.lastUpdated', { time: lastUpdatedAt.value }) : '',
)

const loadKnowledgeBases = async () => {
  kbLoading.value = true
  try {
    const [ownRes, sharedKbs] = await Promise.all([
      listKnowledgeBases() as Promise<any>,
      organizationStore.fetchSharedKnowledgeBases().catch(() => []),
    ])

    const isDocumentKb = (type?: string) => !type || type === 'document'

    const ownKbs = Array.isArray(ownRes?.data) ? ownRes.data : []
    const list: KnowledgeBaseOption[] = ownKbs
      .filter((item: any) => isDocumentKb(item.type))
      .map((item: any) => ({ label: item.name, value: item.id }))

    // Knowledge bases shared to the user with write access (editor/admin)
    // also accept manually-added content, so they must appear in the picker;
    // viewer-only shares are excluded since the backend would reject writes.
    const seen = new Set(list.map((o) => o.value))
    for (const share of sharedKbs) {
      const kb = share?.knowledge_base
      const canWrite = share?.permission === 'editor' || share?.permission === 'admin'
      if (!kb || !canWrite || !isDocumentKb(kb.type) || seen.has(kb.id)) continue
      seen.add(kb.id)
      list.push({ label: kb.name, value: kb.id })
    }

    kbOptions.value = list

    if (mode.value === 'create') {
      const presetKbId = uiStore.manualEditorKBId
      if (presetKbId) {
        const exists = list.find((item) => item.value === presetKbId)
        if (!exists) {
          kbOptions.value.unshift({
            label: t('manualEditor.labels.currentKnowledgeBase'),
            value: presetKbId,
          })
        }
        form.kbId = presetKbId
      } else {
        form.kbId = list[0]?.value ?? ''
      }
    }
  } catch (error) {
    console.error('[ManualEditor] Failed to load knowledge base list:', error)
    kbOptions.value = []
  } finally {
    kbLoading.value = false
  }
}

const parseManualMetadata = (
  metadata: any,
): { content: string; status: ManualStatus; updatedAt?: string } | null => {
  if (!metadata) {
    return null
  }
  try {
    let parsed = metadata
    if (typeof metadata === 'string') {
      parsed = JSON.parse(metadata)
    }
    if (parsed && typeof parsed === 'object') {
      const status = parsed.status === 'publish' ? 'publish' : 'draft'
      return {
        content: parsed.content || '',
        status,
        updatedAt: parsed.updated_at || parsed.updatedAt,
      }
    }
  } catch (error) {
    console.warn('[ManualEditor] Failed to parse manual metadata:', error)
  }
  return null
}

const loadKnowledgeContent = async () => {
  if (!currentKnowledgeId.value) {
    return
  }
  contentLoading.value = true
  try {
    const res: any = await getKnowledgeDetails(currentKnowledgeId.value)
    const data: KnowledgeDetailResponse | undefined = res?.data
    if (!data) {
      MessagePlugin.error(t('manualEditor.error.fetchDetailFailed'))
      return
    }

    form.kbId = data.knowledge_base_id || form.kbId
    const meta = parseManualMetadata(data.metadata)
    form.title =
      data.title ||
      data.file_name?.replace(/\.md$/i, '') ||
      uiStore.manualEditorInitialTitle ||
      ''
    form.content = meta?.content || uiStore.manualEditorInitialContent || ''
    form.status = resolveManualKnowledgeStatus(meta?.status, data.parse_status)
    manualTagIds.value = (data.tags || []).map(tag => String(tag.id))
    if (meta?.updatedAt) {
      lastUpdatedAt.value = meta.updatedAt
    }

    if (form.kbId && !kbOptions.value.find((item) => item.value === form.kbId)) {
      kbOptions.value.unshift({
        label: t('manualEditor.labels.currentKnowledgeBase'),
        value: form.kbId,
      })
    }
  } catch (error) {
    console.error('[ManualEditor] Failed to load manual knowledge:', error)
    MessagePlugin.error(t('manualEditor.error.fetchDetailFailed'))
  } finally {
    contentLoading.value = false
  }
}

const resetForm = () => {
  currentKnowledgeId.value = knowledgeId.value || null
  form.kbId = uiStore.manualEditorKBId || ''
  form.title = uiStore.manualEditorInitialTitle || ''
  form.content = uiStore.manualEditorInitialContent || ''
  form.status = uiStore.manualEditorInitialStatus || 'draft'
  lastUpdatedAt.value = ''
  initialLoaded.value = false
  manualTagIds.value = mode.value === 'create' ? [...uiStore.selectedTagIds] : []
}

const generateDefaultTitle = () => {
  if (uiStore.manualEditorInitialTitle) {
    return uiStore.manualEditorInitialTitle
  }
  return `${t('manualEditor.defaultTitlePrefix')}-${new Date().toLocaleString()}`
}

const initialize = async () => {
  resetForm()
  await loadKnowledgeBases()

  if (mode.value === 'edit') {
    await loadKnowledgeContent()
  } else {
    const presetKbId = uiStore.manualEditorKBId
    if (presetKbId) {
      form.kbId = presetKbId
    } else if (!form.kbId && kbOptions.value.length) {
      form.kbId = kbOptions.value[0].value
    }
    form.title = form.title || generateDefaultTitle()
    form.content = form.content || ''
  }

  initialLoaded.value = true
}

const validateForm = (targetStatus: ManualStatus): boolean => {
  if (!form.kbId) {
    MessagePlugin.warning(t('manualEditor.warning.selectKnowledgeBase'))
    return false
  }
  if (!form.title || !form.title.trim()) {
    MessagePlugin.warning(t('manualEditor.warning.enterTitle'))
    return false
  }
  if (!form.content || !form.content.trim()) {
    MessagePlugin.warning(t('manualEditor.warning.enterContent'))
    return false
  }
  if (targetStatus === 'publish' && form.content.trim().length < 10) {
    MessagePlugin.warning(t('manualEditor.warning.contentTooShort'))
    return false
  }
  return true
}

const handleSave = async (targetStatus: ManualStatus) => {
  if (saving.value || !validateForm(targetStatus)) {
    return
  }
  saving.value = true
  savingAction.value = targetStatus
  try {
    const payload: {
      title: string
      content: string
      status: string
      tag_ids?: string[]
      process_config?: KnowledgeProcessOverrides
      source_report?: ReportSource
    } = {
      title: form.title.trim(),
      content: form.content,
      status: targetStatus,
    }
    if (uiStore.manualEditorSourceReport) payload.source_report = { ...uiStore.manualEditorSourceReport }
    payload.tag_ids = [...manualTagIds.value]

    if (targetStatus === 'publish') {
      let kbInfo: any
      try {
        const kbRes: any = await getKnowledgeBaseById(form.kbId)
        kbInfo = kbRes?.data
      } catch {
        MessagePlugin.error(t('manualEditor.error.fetchDetailFailed'))
        return
      }
      if (!kbInfo) {
        MessagePlugin.error(t('manualEditor.error.fetchDetailFailed'))
        return
      }
      try {
        const confirmResult = await uploadConfirmStore.open({
          mode: 'manual',
          kbInfo,
          manual: {
            kbId: form.kbId,
            knowledgeId: currentKnowledgeId.value || undefined,
            title: payload.title,
            content: payload.content,
            tagIds: [...manualTagIds.value],
          },
        })
        payload.process_config = confirmResult.processConfig
        manualTagIds.value = [...(confirmResult.tagIds || [])]
        payload.tag_ids = [...manualTagIds.value]
      } catch {
        return
      }
    }

    let response: any
    let knowledgeID = currentKnowledgeId.value
    let kbId = form.kbId

    if (mode.value === 'edit' && currentKnowledgeId.value) {
      response = await updateManualKnowledge(currentKnowledgeId.value, payload)
    } else {
      response = await createManualKnowledge(form.kbId, payload)
      knowledgeID = response?.data?.id || knowledgeID
      currentKnowledgeId.value = knowledgeID || null
      uiStore.manualEditorKnowledgeId = currentKnowledgeId.value
      kbId = form.kbId
    }

    if (response?.success) {
      MessagePlugin.success(
        targetStatus === 'draft'
          ? t('manualEditor.success.draftSaved')
          : t('manualEditor.success.published'),
      )
      if (knowledgeID) {
        uiStore.notifyManualEditorSuccess({
          kbId,
          knowledgeId: knowledgeID,
          status: targetStatus,
        })
      }
      uiStore.closeManualEditor()
    } else {
      const message = response?.message || t('manualEditor.error.saveFailed')
      MessagePlugin.error(message)
    }
  } catch (error: any) {
    const message = error?.error?.message || error?.message || t('manualEditor.error.saveFailed')
    MessagePlugin.error(message)
  } finally {
    saving.value = false
  }
}

const handleClose = () => {
  uiStore.closeManualEditor()
}

watch(visible, async (val) => {
  if (val) {
    await nextTick()
    await initialize()
    await nextTick()
    markdownEditor.value?.focus()
  } else resetForm()
})
</script>

<template>
  <SettingDrawer
    :visible="visible"
    :title="dialogTitle"
    :description="$t('manualEditor.description')"
    icon="edit-1"
    width="760px"
    :min-width="560"
    :max-width="1280"
    storage-key="setting-drawer:width:manual-markdown-editor"
    :hide-footer="!initialLoaded"
    @update:visible="(v: boolean) => { visible = v }"
  >
    <template #footer-left>
      <div class="manual-editor-footer-meta">
        <t-tag size="small" theme="warning" variant="light" v-if="form.status === 'draft'">
          {{ $t('manualEditor.status.draftTag') }}
        </t-tag>
        <t-tag size="small" theme="success" variant="light" v-else>
          {{ $t('manualEditor.status.publishedTag') }}
        </t-tag>
      </div>
    </template>

    <template #footer-right>
      <div class="manual-editor-footer-actions">
        <t-button
          theme="default"
          variant="outline"
          class="manual-editor-cancel-btn"
          :disabled="saving"
          @click="handleClose"
        >
          {{ $t('manualEditor.actions.cancel') }}
        </t-button>
        <t-button
          variant="outline"
          theme="default"
          @click="handleSave('draft')"
          :loading="saving && savingAction === 'draft'"
          :disabled="saving && savingAction !== 'draft'"
        >
          {{ $t('manualEditor.actions.saveDraft') }}
        </t-button>
        <t-button
          theme="primary"
          @click="handleSave('publish')"
          :loading="saving && savingAction === 'publish'"
          :disabled="saving && savingAction !== 'publish'"
        >
          {{ $t('manualEditor.actions.publish') }}
        </t-button>
      </div>
    </template>

    <div class="manual-editor" v-if="initialLoaded">
      <section class="setting-drawer__section">
        <h4 class="setting-drawer__section-title">{{ $t('manualEditor.section.basic') }}</h4>

        <div class="form-item">
          <label class="form-label required">{{ $t('manualEditor.form.titleLabel') }}</label>
          <t-input
            v-model="form.title"
            maxlength="100"
            :placeholder="$t('manualEditor.form.titlePlaceholder')"
            showLimitNumber
          />
        </div>

        <div class="form-item">
          <label class="form-label required">{{ $t('manualEditor.form.knowledgeBaseLabel') }}</label>
          <div class="kb-row">
            <t-select
              v-model="form.kbId"
              :disabled="kbDisabled"
              :loading="kbLoading"
              :options="kbOptions"
              :placeholder="$t('manualEditor.form.knowledgeBasePlaceholder')"
              :popup-props="{ attach: 'body', zIndex: 2600 }"
            >
              <template #empty>
                <div style="padding: 20px; text-align: center; color: var(--td-text-color-placeholder);">
                  {{ $t('manualEditor.noDocumentKnowledgeBases') }}
                </div>
              </template>
            </t-select>
            <div class="status-row" v-if="mode === 'edit'">
              <t-tag size="small" theme="warning" variant="light" v-if="form.status === 'draft'">
                {{ $t('manualEditor.status.draftTag') }}
              </t-tag>
              <t-tag size="small" theme="success" variant="light" v-else>
                {{ $t('manualEditor.status.publishedTag') }}
              </t-tag>
            </div>
          </div>
          <p v-if="lastUpdatedText" class="form-desc">{{ lastUpdatedText }}</p>
        </div>
      </section>

      <section class="setting-drawer__section editor-section">
        <h4 class="setting-drawer__section-title">{{ $t('manualEditor.section.content') }}</h4>

        <div v-if="contentLoading" class="loading-placeholder"><t-loading :text="$t('manualEditor.loading.content')" /></div>
        <MarkdownEditor v-else ref="markdownEditor" v-model="form.content" :disabled="saving" />
      </section>
    </div>
    <div v-else class="loading-wrapper">
      <t-loading size="medium" :text="$t('manualEditor.loading.preparing')" />
    </div>
  </SettingDrawer>
</template>

<style scoped lang="less">
/* 复用模型管理同款 SettingDrawer：分组 section / header 图标 / footer 按钮 / 拖拽调宽。
   这里只负责本编辑器特有的内容样式。内容内联渲染（无 teleport），scoped 生效。 */
.manual-editor {
  display: flex;
  flex-direction: column;
}

.manual-editor-footer-meta {
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--td-text-color-placeholder);
}

.manual-editor-footer-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;

  :deep(.t-button) {
    min-width: 88px;
  }
}

.manual-editor-cancel-btn {
  border-color: transparent;
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
  transition: background 0.18s ease, border-color 0.18s ease, color 0.18s ease;

  &:hover {
    border-color: var(--td-component-stroke);
    background: var(--td-bg-color-container-hover);
    color: var(--td-text-color-primary);
  }
}

.form-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.form-label {
  font-size: 13px;
  font-weight: 500;
  color: var(--td-text-color-primary);

  &.required::after {
    content: '*';
    margin-left: 4px;
    color: var(--td-error-color);
  }
}

.form-desc {
  margin: 2px 0 0;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
}

.kb-row {
  display: flex;
  align-items: center;
  gap: 12px;

  :deep(.t-select) {
    flex: 1;
    min-width: 0;
  }
}

.status-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
  white-space: nowrap;
}

/* 内容分组：让编辑区占满，无需依赖父级 flex 链路，直接用视口高度，稳健 */
.editor-section {
  flex: 1;
  min-height: 0;
}

.editor-toolbar {
  display: flex;
  flex-wrap: nowrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 6px 8px;
  background: var(--td-bg-color-secondarycontainer);
  border-bottom: 1px solid var(--td-component-stroke);
  overflow: hidden;
  flex-shrink: 0;
}

.editor-toolbar__format {
  min-width: 0;
  display: flex;
  flex: 1;
  align-items: center;
  gap: 6px;
  overflow-x: auto;

  &::-webkit-scrollbar {
    height: 0;
  }
}

.editor-toolbar__view {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  padding-left: 8px;
  border-left: 1px solid var(--td-component-stroke);
}

.toggle-view-btn {
  min-width: 92px;
  height: 30px;
  padding: 0 10px;
  border: 1px solid var(--td-component-stroke);
  border-radius: 7px;
  background: var(--td-bg-color-container);
  color: var(--td-text-color-secondary);
  font-weight: 500;
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04);
  transition: background 0.18s ease, border-color 0.18s ease, color 0.18s ease, box-shadow 0.18s ease;

  &:hover {
    border-color: rgba(7, 192, 95, 0.45);
    background: rgba(7, 192, 95, 0.06);
    color: var(--td-brand-color);
    box-shadow: 0 2px 6px rgba(7, 192, 95, 0.1);
  }

  &.is-preview {
    border-color: rgba(7, 192, 95, 0.5);
    background: rgba(7, 192, 95, 0.1);
    color: var(--td-brand-color);
  }

  &:active {
    transform: translateY(1px);
    box-shadow: none;
  }

  :deep(.t-button__icon) {
    margin-right: 5px;
    font-size: 15px;
  }
}

.toolbar-group {
  display: flex;
  align-items: center;
  gap: 2px;
}

.toolbar-divider {
  width: 1px;
  height: 18px;
  background: var(--td-component-stroke);
  margin: 0 4px;
}

.toolbar-btn {
  width: 28px;
  height: 28px;
  padding: 0;
  border-radius: 6px;
  color: var(--td-text-color-secondary);
  border: none;
  background: transparent;
  cursor: pointer;
  transition: all 0.2s ease;
  display: flex;
  align-items: center;
  justify-content: center;
  
  .t-icon {
    color: var(--td-text-color-secondary);
    font-size: 16px;
    width: 16px;
    height: 16px;
  }
}

.toolbar-btn:hover {
  background: rgba(7, 192, 95, 0.08);
  color: var(--td-brand-color);
  
  .t-icon {
    color: var(--td-brand-color);
  }
}

.toolbar-btn.active {
  background: rgba(7, 192, 95, 0.12);
  color: var(--td-brand-color);
  
  .t-icon {
    color: var(--td-brand-color);
  }
}

.toolbar-btn:focus-visible {
  outline: none;
  box-shadow: 0 0 0 2px rgba(7, 192, 95, 0.25);
}

.toolbar-btn:active {
  background: rgba(7, 192, 95, 0.15);
  transform: translateY(0.5px);
}

.editor-area {
  /* 抽屉为整屏高，减去 header/footer/基本信息分组的大致高度，
     让编辑区占据剩余空间且不必撑满父级 flex 链路。 */
  height: calc(100vh - 360px);
  min-height: 280px;
  display: flex;
  flex-direction: column;
  border: 1px solid var(--td-component-stroke);
  border-radius: 8px;
  overflow: hidden;
  background: var(--td-bg-color-container);
  transition: border-color 0.2s ease, box-shadow 0.2s ease;

  &:focus-within {
    border-color: var(--td-brand-color);
    box-shadow: 0 0 0 2px rgba(7, 192, 95, 0.1);
  }
}

.editor-pane {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--td-bg-color-container);
}

:deep(.editor-textarea) {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  height: 100%;

  .t-textarea__inner {
    flex: 1;
    height: 100% !important;
    resize: none;
    border: none;
    border-radius: 0;
    padding: 14px 16px;
    font-family: var(--app-font-family-mono);
    font-size: 14px;
    line-height: 1.7;
    background: var(--td-bg-color-container);

    &:focus {
      box-shadow: none;
    }
  }
}

.editor-pane--preview {
  background: var(--td-bg-color-container);
}

.preview-container {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 16px;
  background: var(--td-bg-color-container);
  font-size: 14px;
  line-height: 1.7;
  color: var(--td-text-color-primary);

  :deep(h1),
  :deep(h2),
  :deep(h3),
  :deep(h4) {
    margin-top: 16px;
    margin-bottom: 8px;
  }

  :deep(code) {
    background: var(--td-bg-color-container-hover);
    padding: 2px 4px;
    border-radius: 4px;
    font-family: var(--app-font-family-mono);
  }

  :deep(pre) {
    background: var(--td-bg-color-container-hover);
    padding: 12px;
    border-radius: 6px;
    overflow: auto;
  }

  :deep(blockquote) {
    border-left: 4px solid var(--td-brand-color);
    padding-left: 12px;
    color: var(--td-text-color-secondary);
    margin: 16px 0;
    background: rgba(7, 192, 95, 0.08);
  }

  :deep(a) {
    color: var(--td-brand-color);
  }
}

.loading-wrapper,
.loading-placeholder {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: 1;
  min-height: 280px;
  padding: 20px;
}

.empty-preview {
  color: var(--td-text-color-placeholder);
}
</style>
