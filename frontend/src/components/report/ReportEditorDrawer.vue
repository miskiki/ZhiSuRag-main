<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import MarkdownEditor from '@/components/markdown/MarkdownEditor.vue'
import { useUIStore } from '@/stores/ui'
import { useAuthStore } from '@/stores/auth'
import { useReportDocument } from '@/composables/useReportDocument'
import { createReportDraft, hasReportChanges, reportSections, moveReportSection, deleteReportSection } from '@/utils/reportEditorState'
import type { ReportContent, ReportFormat } from '@/types/report'

const { t } = useI18n()
const ui = useUIStore()
const auth = useAuthStore()
const report = useReportDocument(() => ui.reportEditorMessageId)
const base = ref<ReportContent | null>(null)
const draft = reactive({ title: '', markdown: '' })
const loading = ref(false)
const failure = ref('')
const conflict = ref(false)
const saving = ref(false)
const exporting = ref<ReportFormat | null>(null)
const confirmDiscard = ref(false)
const pendingMessageId = ref('')
const editor = ref<InstanceType<typeof MarkdownEditor>>()
const previewing = ref(false)
const canEdit = computed(() => auth.hasRole('contributor'))
const dirty = computed(() => !!base.value && hasReportChanges(base.value, draft))
const sections = computed(() => reportSections(draft.markdown))
const status = computed(() => dirty.value ? t('reportDocument.unsaved') : base.value?.saved ? t('reportDocument.savedVersion', { n: base.value.revision }) : t('reportDocument.initialVersion'))
let loadGeneration = 0
let openedMessageId = ''

async function load() {
  const generation = ++loadGeneration
  loading.value = true
  failure.value = ''
  conflict.value = false
  base.value = null
  try {
    const content = await report.refresh()
    if (generation !== loadGeneration || !ui.reportEditorVisible) return
    base.value = content
    Object.assign(draft, createReportDraft(content))
  } catch { if (generation === loadGeneration) failure.value = t('reportDocument.loadFailed') }
  finally { if (generation === loadGeneration) loading.value = false }
}
watch(() => [ui.reportEditorVisible, ui.reportEditorMessageId] as const, ([visible, id]) => {
  if (!visible) { ++loadGeneration; openedMessageId = ''; base.value = null; draft.title = ''; draft.markdown = ''; return }
  if (!id || id === openedMessageId) return
  if (openedMessageId && dirty.value) {
    pendingMessageId.value = id
    confirmDiscard.value = true
    ui.reportEditorMessageId = openedMessageId
    return
  }
  openedMessageId = id
  void load()
}, { flush: 'sync' })
function close() {
  if (saving.value || exporting.value) return
  if (dirty.value) { confirmDiscard.value = true; return }
  ui.closeReportEditor()
}
function discard() {
  confirmDiscard.value = false
  if (pendingMessageId.value) {
    base.value = null
    openedMessageId = ''
    ui.reportEditorMessageId = pendingMessageId.value
    pendingMessageId.value = ''
  } else ui.closeReportEditor()
}
function continueEditing() { confirmDiscard.value = false; pendingMessageId.value = '' }
async function save() {
  if (!base.value || saving.value || !canEdit.value) return
  if (!draft.title.trim() || !draft.markdown.trim()) { MessagePlugin.warning(t('reportDocument.emptyBody')); return }
  saving.value = true
  try {
    const content = await report.save({ base_revision: base.value.revision, title: draft.title.trim(), body_markdown: draft.markdown })
    base.value = content
    Object.assign(draft, createReportDraft(content))
    conflict.value = false
    MessagePlugin.success(t('reportDocument.saveSuccess'))
  } catch (error: any) {
    conflict.value = error?.response?.status === 409 || error?.status === 409 || error?.code === 409
    MessagePlugin.error(conflict.value ? t('reportDocument.conflict') : t('reportDocument.saveFailed'))
  } finally { saving.value = false }
}
async function exportSaved(format: ReportFormat) {
  if (exporting.value || saving.value) return
  exporting.value = format
  try { await report.exportSaved(format) }
  catch (error: any) { MessagePlugin.error(error?.message || t('reportDocument.exportFailed')) }
  finally { exporting.value = null }
}
function editSection(start: number, direction: -1 | 1) { draft.markdown = moveReportSection(draft.markdown, start, direction) }
</script>

<template>
  <SettingDrawer :visible="ui.reportEditorVisible" :title="t('reportDocument.edit')" :description="status" icon="file-edit"
    class="report-editor-drawer"
    width="1120px" :min-width="340" :max-width="1400" storage-key="setting-drawer:width:report-editor"
    :close-on-overlay-click="false" @update:visible="value => { if (!value) close() }">
    <div v-if="loading" class="report-editor__state"><t-loading :text="t('common.loading')" /></div>
    <div v-else-if="failure" class="report-editor__state" role="alert">
      <p>{{ failure }}</p><t-button variant="outline" @click="load">{{ t('reportDocument.retry') }}</t-button>
    </div>
    <div v-else-if="base" class="report-editor">
      <label class="report-editor__title">{{ t('reportDocument.title') }}
        <t-input v-model="draft.title" :maxlength="300" :disabled="!canEdit || saving" />
      </label>
      <p v-if="conflict" class="report-editor__conflict" role="alert">{{ t('reportDocument.conflict') }}</p>
      <div class="report-editor__workspace" :class="{ 'report-editor__workspace--preview': previewing }">
        <aside v-show="!previewing" class="report-editor__outline" :aria-label="t('reportDocument.chapters')">
          <div class="report-editor__outline-heading">{{ t('reportDocument.chapters') }}</div>
          <ol>
            <li v-for="section in sections" :key="section.start" :style="{ paddingLeft: `${(section.level - 1) * 10}px` }">
              <button type="button" class="report-editor__chapter-title" @click="editor?.focusAt(section.start)">{{ section.title }}</button>
              <div v-if="canEdit" class="report-editor__chapter-actions">
                <t-button size="small" variant="text" :aria-label="t('reportDocument.moveUp')" :title="t('reportDocument.moveUp')" :disabled="saving" @click="editSection(section.start, -1)"><t-icon name="chevron-up" /></t-button>
                <t-button size="small" variant="text" :aria-label="t('reportDocument.moveDown')" :title="t('reportDocument.moveDown')" :disabled="saving" @click="editSection(section.start, 1)"><t-icon name="chevron-down" /></t-button>
                <t-popconfirm :content="t('reportDocument.deleteChapterConfirm')" @confirm="draft.markdown = deleteReportSection(draft.markdown, section.start)">
                  <t-button size="small" variant="text" :aria-label="t('reportDocument.deleteChapter')" :title="t('reportDocument.deleteChapter')" :disabled="saving"><t-icon name="delete" /></t-button>
                </t-popconfirm>
              </div>
            </li>
          </ol>
          <t-button v-if="canEdit" size="small" variant="outline" :disabled="saving" @click="draft.markdown += `\n\n# ${t('reportDocument.newChapter')}\n\n`">{{ t('reportDocument.addChapter') }}</t-button>
        </aside>
        <MarkdownEditor ref="editor" v-model="draft.markdown" :disabled="!canEdit || saving" @preview-change="previewing = $event" />
      </div>
    </div>
    <template #footer-left><span class="report-editor__hint">{{ t('reportDocument.exportSavedHint') }}</span></template>
    <template #footer-right>
      <div class="report-editor__actions">
        <t-button theme="default" variant="outline" :disabled="saving || !!exporting" @click="close">{{ t('common.close') }}</t-button>
        <t-button variant="outline" :loading="exporting === 'docx'" :disabled="!base || saving || !!exporting" @click="exportSaved('docx')">{{ t('reportDocument.word') }}</t-button>
        <t-button variant="outline" :loading="exporting === 'pdf'" :disabled="!base || saving || !!exporting" @click="exportSaved('pdf')">{{ t('reportDocument.pdf') }}</t-button>
        <t-button v-if="canEdit" theme="primary" :loading="saving" :disabled="!base || !!exporting || (!dirty && !!base?.saved)" @click="save">{{ t('common.save') }}</t-button>
      </div>
    </template>
  </SettingDrawer>
  <t-dialog attach="body" :visible="confirmDiscard" :header="t('reportDocument.unsaved')" :body="t('reportDocument.discardHint')"
    :confirm-btn="t('reportDocument.discard')" :cancel-btn="t('reportDocument.continueEditing')" :z-index="2600"
    @confirm="discard" @cancel="continueEditing" @close="continueEditing" />
</template>

<style scoped lang="less">
.report-editor { display: flex; flex-direction: column; gap: 18px; height: 100%; min-height: 520px; }
.report-editor__title { display: grid; gap: 8px; font-weight: 500; color: var(--td-text-color-primary); }
.report-editor__workspace { display: grid; grid-template-columns: 190px minmax(0, 1fr); flex: 1; min-height: 440px; gap: 16px; }
.report-editor__workspace--preview { grid-template-columns: minmax(0, 1fr); }
.report-editor__outline { border-right: 1px solid var(--td-component-stroke); padding-right: 12px; max-height: 70vh; overflow: auto; }
.report-editor__outline-heading { font-weight: 600; margin-bottom: 12px; }
.report-editor__outline ol { list-style: none; padding: 0; margin: 0 0 12px; }
.report-editor__outline li { margin-bottom: 10px; }
.report-editor__chapter-title { display: block; background: transparent; border: 0; padding: 0; font: inherit; text-align: left; color: var(--td-text-color-primary); font-size: 13px; line-height: 1.6; overflow-wrap: anywhere; cursor: pointer; }
.report-editor__chapter-title:hover { color: var(--td-brand-color); }
.report-editor__chapter-title:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
.report-editor__chapter-actions { display: flex; gap: 2px; }
.report-editor__hint { max-width: 340px; display: block; color: var(--td-text-color-secondary); font-size: 12px; }
.report-editor__actions { display: flex; flex-wrap: wrap; gap: 8px; justify-content: flex-end; }
.report-editor__state { padding: 70px 24px; text-align: center; }
.report-editor__conflict { margin: 0; color: var(--td-warning-color); }
@media (max-width: 760px) { .report-editor__workspace { grid-template-columns: minmax(0,1fr); } .report-editor__outline { max-height: 160px; border-right: none; border-bottom: 1px solid var(--td-component-stroke); padding-bottom: 12px; } .report-editor__hint { max-width: 200px; } }
</style>

<style lang="less">
.report-editor-drawer {
  .t-drawer__content-wrapper { max-width: 100vw; }
  .setting-drawer__footer { flex-wrap: wrap; }
  .setting-drawer__footer-right { max-width: 100%; }
}
</style>
