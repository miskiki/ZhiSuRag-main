<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { changeReportTask, getReport, type ReportTask } from '@/api/report'
import { getReportDocument } from '@/api/reportDocument'
import type { ReportContent } from '@/types/report'

const props = defineProps<{ jobId: string; messageId: string }>()
const emit = defineEmits<{ body: [report: ReportContent | undefined] }>()
const { t, locale } = useI18n()
const task = ref<ReportTask>()
const failed = ref(false)
const bodyFailed = ref(false)
const bodyReady = ref(false)
const busy = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined
let generation = 0

const active = computed(() => task.value?.status === 'queued' || task.value?.status === 'running')
const canRetry = computed(() => ['failed', 'paused'].includes(task.value?.status || ''))
const canReadBody = computed(() => ['succeeded', 'needs_review', 'export_incomplete'].includes(task.value?.status || ''))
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
  if (token !== generation || !props.messageId || (!canReadBody.value && !failed.value)) return
  try {
    const { data } = await getReportDocument(props.messageId)
    if (token !== generation) return
    bodyReady.value = true
    bodyFailed.value = false
    emit('body', data)
  } catch {
    if (token === generation && canReadBody.value) bodyFailed.value = true
  }
}

function refresh() {
  stopPolling()
  if (props.jobId) void poll(props.jobId, generation)
}

watch(() => [props.jobId, props.messageId], () => {
  task.value = undefined
  failed.value = false
  bodyFailed.value = false
  bodyReady.value = false
  emit('body', undefined)
  refresh()
}, { immediate: true })
onUnmounted(stopPolling)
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

</script>

<template>
  <section class="report-task-card" :class="{ 'report-task-card--ready': bodyReady }" aria-live="polite">
    <div v-if="task" class="report-task-card__line">
      <strong v-if="!bodyReady">{{ task.request.title }}</strong>
      <span>{{ statusText }}</span>
      <span v-if="task.revision">{{ copy('版本', 'Revision') }} {{ task.revision }}</span>
      <span v-if="active && task.stage_total">{{ task.stage_done || 0 }} / {{ task.stage_total }}</span>
    </div>
    <p v-if="task && (!bodyReady || task.status !== 'succeeded')">{{ task.error || task.message }}</p>
    <p v-if="bodyFailed">{{ t('reportDocument.loadFailed') }}</p>
    <p v-if="failed && !bodyReady">{{ copy('暂时无法读取任务状态', 'Could not read the report status') }}</p>
    <p v-else-if="!task && !bodyReady">{{ copy('正在读取任务状态', 'Loading the report status') }}</p>
    <div class="report-task-card__line">
      <t-button v-if="(failed && !bodyReady) || bodyFailed" size="small" variant="outline" @click="refresh">{{ copy('刷新', 'Refresh') }}</t-button>
      <t-button v-if="active" size="small" variant="outline" :loading="busy" @click="change('pause')">{{ copy('暂停', 'Pause') }}</t-button>
      <t-button v-if="canRetry" size="small" variant="outline" :loading="busy" @click="change('retry')">{{ copy('继续或重试', 'Resume or retry') }}</t-button>
    </div>
  </section>
</template>

<style scoped>
.report-task-card { padding: 12px 14px; margin: 8px 0; border: 1px solid var(--td-component-border); border-radius: 8px; }
.report-task-card--ready { padding: 0; border: 0; font-size: 13px; color: var(--td-text-color-secondary); }
.report-task-card__line { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; }
.report-task-card p { margin: 6px 0; color: var(--td-text-color-secondary); }
</style>
