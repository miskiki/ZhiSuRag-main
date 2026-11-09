<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { changeReportTask, downloadReport, getReport, getReportChapters, saveBlob, saveReportChapter, type ReportArtifact, type ReportChapters, type ReportTask } from '@/api/report'

const props = defineProps<{ jobId: string }>()
const { t, locale } = useI18n()
const task = ref<ReportTask>()
const failed = ref(false)
const busy = ref(false)
const previewVisible = ref(false)
const previewURL = ref('')
const previewLoading = ref(false)
const editorVisible = ref(false)
const editor = ref<ReportChapters>()
const selectedChapter = ref(0)
const chapterText = ref('')
const chapterLoading = ref(false)
const chapterChanged = ref(false)
let chapterRequest = 0
let timer: ReturnType<typeof setTimeout> | undefined
let generation = 0

const active = computed(() => task.value?.status === 'queued' || task.value?.status === 'running')
const canRetry = computed(() => ['failed', 'paused', 'needs_review', 'export_incomplete'].includes(task.value?.status || ''))
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const statuses: Record<string, [string, string]> = {
  queued: ['排队中', 'Queued'],
  running: ['生成中', 'Running'],
  succeeded: ['全部完成', 'Complete'],
  failed: ['任务失败', 'Failed'],
  paused: ['已暂停', 'Paused'],
  needs_review: ['待核验', 'Review required'],
  export_incomplete: ['部分格式导出失败', 'Some exports failed'],
}
const statusText = computed(() => {
  const label = statuses[task.value?.status || '']
  return label ? copy(...label) : ''
})

function stopPolling() {
  generation++
  if (timer) clearTimeout(timer)
  timer = undefined
}

async function poll(id: string, token: number, errors = 0) {
  try {
    const { data } = await getReport(id)
    if (token !== generation) return
    task.value = data
    failed.value = false
    if (active.value) timer = setTimeout(() => void poll(id, token), 2000)
  } catch {
    if (token !== generation) return
    failed.value = true
    if (errors < 2 && (!task.value || active.value)) {
      timer = setTimeout(() => void poll(id, token, errors + 1), 3000)
    }
  }
}

function refresh() {
  stopPolling()
  if (props.jobId) void poll(props.jobId, generation)
}

watch(() => props.jobId, () => {
  task.value = undefined
  failed.value = false
  refresh()
}, { immediate: true })
onUnmounted(stopPolling)
function clearPreview() {
  if (previewURL.value) URL.revokeObjectURL(previewURL.value)
  previewURL.value = ''
}
watch(previewVisible, visible => { if (!visible) clearPreview() })
onUnmounted(clearPreview)

async function preview() {
  previewLoading.value = true
  const id = props.jobId
  try {
    const blob = await downloadReport(id, 'pdf', task.value?.revision)
    if (id !== props.jobId) return
    clearPreview()
    previewURL.value = URL.createObjectURL(new Blob([blob], { type: 'application/pdf' }))
    previewVisible.value = true
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('reportDocument.exportFailed'))
  } finally {
    previewLoading.value = false
  }
}

async function change(action: 'pause' | 'retry') {
  busy.value = true
  const id = props.jobId
  try {
    const { data } = await changeReportTask(id, action)
    if (id === props.jobId) task.value = data
  } catch (error: any) {
    MessagePlugin.error(error?.message || copy('任务操作失败', 'Could not update the report task'))
  } finally {
    busy.value = false
    if (id === props.jobId) refresh()
  }
}

async function download(artifact: ReportArtifact, revision = task.value?.revision) {
  try {
    saveBlob(await downloadReport(props.jobId, artifact.format, revision), artifact.name)
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('reportDocument.exportFailed'))
  }
}

async function loadChapter(index: number) {
  const request = ++chapterRequest
  chapterLoading.value = true
  try {
    const { data } = await getReportChapters(props.jobId, index)
    if (request !== chapterRequest) return
    if (editor.value?.revision !== data.revision) throw new Error(copy('报告版本已更新，请重新打开。', 'The report revision changed. Reopen the editor.'))
    selectedChapter.value = index
    chapterText.value = data.text || ''
    chapterChanged.value = false
  } catch (error: any) {
    MessagePlugin.error(error?.message || copy('读取章节失败', 'Could not read the chapter'))
  } finally {
    if (request === chapterRequest) chapterLoading.value = false
  }
}

async function openEditor() {
  try {
    const { data } = await getReportChapters(props.jobId)
    editor.value = data
    editorVisible.value = true
    if (data.chapters.length) await loadChapter(data.chapters[0].index)
  } catch (error: any) {
    MessagePlugin.error(error?.message || copy('读取章节失败', 'Could not read the chapters'))
  }
}

async function saveChapter() {
  if (!editor.value) return
  chapterLoading.value = true
  try {
    const { data } = await saveReportChapter(props.jobId, { index: selectedChapter.value, revision: editor.value.revision, text: chapterText.value })
    task.value = data
    chapterChanged.value = false
    editorVisible.value = false
    refresh()
  } catch (error: any) {
    MessagePlugin.error(error?.message || copy('保存章节失败', 'Could not save the chapter'))
  } finally {
    chapterLoading.value = false
  }
}
</script>

<template>
  <section class="report-task-card" aria-live="polite">
    <div v-if="task" class="report-task-card__line">
      <strong>{{ task.request.title }}</strong>
      <span>{{ statusText }}</span>
      <span v-if="task.revision">{{ copy('版本', 'Revision') }} {{ task.revision }}</span>
      <span v-if="active && task.stage_total">{{ task.stage_done || 0 }} / {{ task.stage_total }}</span>
    </div>
    <p v-if="task">{{ task.error || task.message }}</p>
    <p v-if="failed">{{ copy('暂时无法读取任务状态', 'Could not read the report status') }}</p>
    <p v-else-if="!task">{{ copy('正在读取任务状态', 'Loading the report status') }}</p>
    <div class="report-task-card__line">
      <t-button v-if="failed" size="small" variant="outline" @click="refresh">{{ copy('刷新', 'Refresh') }}</t-button>
      <t-button v-if="active" size="small" variant="outline" :loading="busy" @click="change('pause')">{{ copy('暂停', 'Pause') }}</t-button>
      <t-button v-if="canRetry" size="small" variant="outline" :loading="busy" @click="change('retry')">{{ copy('继续或重试', 'Resume or retry') }}</t-button>
      <t-button v-if="!failed && task?.artifacts?.some(a => a.format === 'pdf')" size="small" variant="outline" :loading="previewLoading" @click="preview">
        {{ copy('格式预览', 'Preview PDF') }}
      </t-button>
      <t-button v-if="!failed && !active && task?.artifacts?.length" size="small" variant="outline" @click="openEditor">
        {{ copy('编辑报告', 'Edit report') }}
      </t-button>
      <t-button v-for="artifact in failed ? [] : task?.artifacts || []" :key="artifact.format" size="small" variant="outline" @click="download(artifact)">
        {{ artifact.format === 'pdf' ? t('reportDocument.pdf') : t('reportDocument.word') }}
      </t-button>
    </div>
    <t-dialog v-model:visible="previewVisible" :header="task?.request.title" attach="body" placement="center"
      width="min(96vw, 1360px)" :footer="false">
      <iframe v-if="previewURL" class="report-task-card__preview" :src="previewURL" :title="copy('报告 PDF 预览', 'Report PDF preview')" />
    </t-dialog>
    <t-dialog v-model:visible="editorVisible" :header="copy('编辑报告章节', 'Edit report chapter')" attach="body" placement="center"
      width="min(95vw, 960px)"
      :footer="false" :close-btn="!chapterChanged" :close-on-overlay-click="!chapterChanged" :close-on-esc-keydown="!chapterChanged">
      <template v-if="editor">
        <p>{{ copy('仅编辑分析文字，指标表保持已核验数值。保存后将生成新版本。', 'Edit narrative only. Verified tables are preserved. Saving creates a new revision.') }}</p>
        <label>{{ copy('章节', 'Chapter') }}
          <select :value="selectedChapter" :disabled="chapterLoading || chapterChanged" @change="loadChapter(Number(($event.target as HTMLSelectElement).value))">
            <option v-for="chapter in editor.chapters" :key="chapter.index" :value="chapter.index">{{ chapter.title }}</option>
          </select>
        </label>
        <textarea v-model="chapterText" class="report-task-card__editor" :aria-label="copy('章节正文', 'Chapter text')" :disabled="chapterLoading" maxlength="20000" @input="chapterChanged = true" />
        <t-button size="small" :loading="chapterLoading" :disabled="!chapterChanged || !chapterText.trim()" @click="saveChapter">
          {{ copy('保存并重新导出', 'Save and re-export') }}
        </t-button>
        <t-button v-if="chapterChanged" size="small" variant="text" :disabled="chapterLoading" @click="loadChapter(selectedChapter)">
          {{ copy('放弃本章改动', 'Discard chapter edits') }}
        </t-button>
        <div v-for="version in editor.history || []" :key="version.revision" class="report-task-card__line">
          <span>{{ copy('历史版本', 'Previous revision') }} {{ version.revision }}</span>
          <t-button v-for="artifact in version.artifacts" :key="artifact.format" size="small" variant="text" @click="download(artifact, version.revision)">
            {{ artifact.format === 'pdf' ? t('reportDocument.pdf') : t('reportDocument.word') }}
          </t-button>
        </div>
      </template>
    </t-dialog>
  </section>
</template>

<style scoped>
.report-task-card { padding: 12px 14px; margin: 8px 0; border: 1px solid var(--td-component-border); border-radius: 8px; }
.report-task-card__line { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; }
.report-task-card p { margin: 6px 0; color: var(--td-text-color-secondary); }
.report-task-card__preview { width: 100%; height: 75vh; border: 0; }
.report-task-card__editor { display: block; width: 100%; min-height: 40vh; margin: 12px 0; padding: 10px; resize: vertical; }
</style>
