<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { changeReportTask, getReport, type ReportTask } from '@/api/report'

const props = defineProps<{ jobId: string }>()
const emit = defineEmits<{ ready: [jobId: string] }>()
const { t, locale } = useI18n()
const task = ref<ReportTask>()
const failed = ref(false)
const busy = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined
let generation = 0

const active = computed(() => task.value?.status === 'queued' || task.value?.status === 'running')
const canRetry = computed(() => ['failed', 'paused'].includes(task.value?.status || ''))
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
    if (['succeeded', 'needs_review', 'export_incomplete'].includes(data.status)) emit('ready', id)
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
    </div>
  </section>
</template>

<style scoped>
.report-task-card { padding: 12px 14px; margin: 8px 0; border: 1px solid var(--td-component-border); border-radius: 8px; }
.report-task-card__line { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; }
.report-task-card p { margin: 6px 0; color: var(--td-text-color-secondary); }
</style>
