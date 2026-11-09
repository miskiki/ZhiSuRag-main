<script setup lang="ts">
import { ref } from 'vue'
import { MessagePlugin } from 'tdesign-vue-next'
import { useI18n } from 'vue-i18n'
import { useUIStore } from '@/stores/ui'
import { useAuthStore } from '@/stores/auth'
import { useReportDocument } from '@/composables/useReportDocument'
import type { ReportFormat } from '@/types/report'
const props = defineProps<{ messageId: string }>()
const { t } = useI18n()
const ui = useUIStore()
const auth = useAuthStore()
const report = useReportDocument(() => props.messageId)
const downloading = ref<ReportFormat | null>(null)
async function download(format: ReportFormat) {
  if (downloading.value) return
  downloading.value = format
  try { await report.exportSaved(format) }
  catch (error: any) { MessagePlugin.error(error?.message || t('reportDocument.exportFailed')) }
  finally { downloading.value = null }
}
</script>
<template>
  <t-button v-if="auth.hasRole('contributor')" class="answer-toolbar__report-action" size="small" variant="outline" shape="round" @click.stop="ui.openReportEditor({ messageId })">{{ t('reportDocument.edit') }}</t-button>
  <t-button class="answer-toolbar__report-action" size="small" variant="outline" shape="round" :loading="downloading === 'docx'" :disabled="!!downloading" @click.stop="download('docx')">{{ t('reportDocument.word') }}</t-button>
  <t-button class="answer-toolbar__report-action" size="small" variant="outline" shape="round" :loading="downloading === 'pdf'" :disabled="!!downloading" @click.stop="download('pdf')">{{ t('reportDocument.pdf') }}</t-button>
</template>
