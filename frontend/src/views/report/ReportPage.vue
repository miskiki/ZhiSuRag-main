<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { useAuthStore } from '@/stores/auth'
import { useUIStore } from '@/stores/ui'
import { listReportDocuments, listReportVersions, exportReportDocument, downloadReportBlob } from '@/api/reportDocument'
import MarkdownEditor from '@/components/markdown/MarkdownEditor.vue'
import type { ReportContent, ReportFormat } from '@/types/report'
const { t, locale } = useI18n()
const auth = useAuthStore()
const ui = useUIStore()
const loading = ref(false)
const error = ref(false)
const items = ref<ReportContent[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = 20
const versions = ref<ReportContent[]>([])
const history = ref(false)
const historyLoading = ref(false)
const historyError = ref(false)
const historyReport = ref<ReportContent | null>(null)
const selectedVersion = ref<ReportContent | null>(null)
const downloading = ref('')
let loadGeneration = 0
let historyGeneration = 0
async function load() {
  const generation = ++loadGeneration
  loading.value = true
  error.value = false
  try {
    const response = await listReportDocuments(page.value, pageSize)
    if (generation !== loadGeneration) return
    items.value = response.data.items || []
    total.value = response.data.total || 0
  } catch { if (generation === loadGeneration) error.value = true }
  finally { if (generation === loadGeneration) loading.value = false }
}
async function openHistory(report: ReportContent) {
  const generation = ++historyGeneration
  historyReport.value = report
  history.value = true
  historyLoading.value = true
  historyError.value = false
  versions.value = []
  selectedVersion.value = null
  try {
    const response = await listReportVersions(report.report_id!)
    if (generation !== historyGeneration || !history.value) return
    versions.value = response.data
    selectedVersion.value = response.data.find(version => version.revision === report.revision) || response.data[0] || null
  } catch { if (generation === historyGeneration) historyError.value = true }
  finally { if (generation === historyGeneration) historyLoading.value = false }
}
async function download(report: ReportContent, format: ReportFormat) {
  if (downloading.value) return
  downloading.value = `${report.message_id}:${report.revision}:${format}`
  try {
    const blob = await exportReportDocument(report.message_id, format, report.revision)
    downloadReportBlob(blob, `${report.title}-V${report.revision}`, format)
  } catch (cause: any) { MessagePlugin.error(cause?.message || t('reportDocument.exportFailed')) }
  finally { downloading.value = '' }
}
function formatTime(value?: string) {
  if (!value) return '—'
  const parsed = new Date(value)
  return Number.isNaN(parsed.getTime()) ? value : new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(parsed)
}
watch(page, () => void load())
watch(() => ui.reportEditorVisible, (visible, previous) => { if (!visible && previous) void load() })
watch(history, visible => { if (!visible) ++historyGeneration })
onMounted(load)
</script>
<template>
  <main class="report-records">
    <header class="report-records__header">
      <div><h1>{{ t('reportDocument.records') }}</h1><p>{{ t('reportDocument.recordsHint') }}</p></div>
      <t-button variant="outline" :loading="loading" @click="load"><t-icon name="refresh" />{{ t('report.refresh') }}</t-button>
    </header>
    <div v-if="error" class="report-records__state" role="alert"><p>{{ t('reportDocument.loadFailed') }}</p><t-button variant="outline" @click="load">{{ t('reportDocument.retry') }}</t-button></div>
    <div v-else-if="loading" class="report-records__state"><t-loading :text="t('common.loading')" /></div>
    <div v-else-if="!items.length" class="report-records__state"><t-icon name="file" size="36px" /><h2>{{ t('reportDocument.emptyRecords') }}</h2><p>{{ t('reportDocument.emptyRecordsHint') }}</p></div>
    <div v-else class="report-records__list">
      <article v-for="report in items" :key="report.report_id" class="report-records__item">
        <div class="report-records__details"><h2>{{ report.title }}</h2><p><t-tag size="small" variant="light" theme="success">V{{ report.revision }}</t-tag><span>{{ t('reportDocument.updatedAt') }} {{ formatTime(report.updated_at) }}</span></p></div>
        <div class="report-records__actions">
          <t-button v-if="auth.hasRole('contributor')" size="small" variant="outline" @click="ui.openReportEditor({ messageId: report.message_id })">{{ t('reportDocument.edit') }}</t-button>
          <t-button size="small" variant="outline" @click="openHistory(report)">{{ t('reportDocument.versions') }}</t-button>
          <t-button size="small" variant="outline" :disabled="!!downloading" :loading="downloading === `${report.message_id}:${report.revision}:docx`" @click="download(report, 'docx')">{{ t('reportDocument.word') }}</t-button>
          <t-button size="small" variant="outline" :disabled="!!downloading" :loading="downloading === `${report.message_id}:${report.revision}:pdf`" @click="download(report, 'pdf')">{{ t('reportDocument.pdf') }}</t-button>
        </div>
      </article>
    </div>
    <t-pagination v-if="!error && total > pageSize" v-model="page" :total="total" :page-size="pageSize" :show-page-size="false" class="report-records__pagination" />
    <t-dialog v-model:visible="history" :header="t('reportDocument.versions')" width="min(940px, 94vw)" :footer="false" :close-on-overlay-click="false">
      <div v-if="historyLoading" class="report-records__state"><t-loading :text="t('common.loading')" /></div>
      <div v-else-if="historyError" class="report-records__state" role="alert"><p>{{ t('reportDocument.loadFailed') }}</p><t-button v-if="historyReport" @click="openHistory(historyReport)">{{ t('reportDocument.retry') }}</t-button></div>
      <div v-else-if="selectedVersion" class="report-records__history">
        <div class="report-records__history-toolbar">
          <t-select :value="selectedVersion.revision" :aria-label="t('reportDocument.version')" :options="versions.map(version => ({ value: version.revision, label: `V${version.revision} · ${formatTime(version.updated_at)}` }))" @change="(value: any) => selectedVersion = versions.find(version => version.revision === value) || selectedVersion" />
          <t-button variant="outline" :disabled="!!downloading" @click="download(selectedVersion, 'docx')">{{ t('reportDocument.word') }}</t-button>
          <t-button variant="outline" :disabled="!!downloading" @click="download(selectedVersion, 'pdf')">{{ t('reportDocument.pdf') }}</t-button>
        </div>
        <p>{{ t('reportDocument.historicalHint') }}</p>
        <h3>{{ selectedVersion.title }}</h3>
        <MarkdownEditor :model-value="selectedVersion.body_markdown" disabled />
      </div>
    </t-dialog>
  </main>
</template>
<style scoped lang="less">
.report-records { max-width: 1160px; margin: 0 auto; padding: 28px 24px 60px; color: var(--td-text-color-primary); }
.report-records__header { display: flex; justify-content: space-between; align-items: center; gap: 20px; margin-bottom: 28px; }
.report-records__header h1 { font-size: 24px; font-weight: 600; margin: 0 0 8px; }
.report-records__header p, .report-records__state p, .report-records__history > p { color: var(--td-text-color-secondary); font-size: 13px; margin: 0; line-height: 1.8; }
.report-records__list { display: grid; gap: 14px; }
.report-records__item { display: flex; align-items: center; justify-content: space-between; gap: 20px; padding: 22px; background: var(--td-bg-color-container); border: 1px solid var(--td-component-stroke); border-radius: 12px; }
.report-records__details { min-width: 0; }
.report-records__details h2 { margin: 0 0 10px; font-size: 16px; font-weight: 600; overflow-wrap: anywhere; }
.report-records__details p { display: flex; align-items: center; gap: 10px; margin: 0; font-size: 12px; color: var(--td-text-color-secondary); }
.report-records__actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; flex-shrink: 0; }
.report-records__state { padding: 80px 24px; text-align: center; display: grid; justify-items: center; gap: 16px; }
.report-records__state h2 { font-size: 18px; font-weight: 500; margin: 0; }
.report-records__pagination { margin-top: 24px; }
.report-records__history { display: grid; gap: 14px; }
.report-records__history-toolbar { display: flex; flex-wrap: wrap; gap: 8px; }
.report-records__history-toolbar :deep(.t-select__wrap) { flex: 1; min-width: 160px; }
.report-records__history :deep(.markdown-editor) { max-height: 60vh; }
@media (max-width: 900px) { .report-records__item { flex-direction: column; align-items: stretch; } .report-records__actions { justify-content: flex-start; } }
</style>
