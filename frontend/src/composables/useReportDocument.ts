import { computed, shallowReactive, toValue, type MaybeRefOrGetter } from 'vue'
import { getReportDocument, saveReportVersion, exportReportDocument, downloadReportBlob } from '@/api/reportDocument'
import { createReportDocumentSession, type ReportDocumentState, type ReportSaveInput } from '@/utils/reportDocumentState'
import type { ReportFormat } from '@/types/report'

const sessions = new Map<string, ReturnType<typeof createReportDocumentSession>>()
function sessionFor(messageId: string) {
  if (!sessions.has(messageId)) {
    const state = shallowReactive<ReportDocumentState>({ snapshot: null, loading: false, saving: false, error: null })
    sessions.set(messageId, createReportDocumentSession(messageId, {
      load: async id => {
        const response = await getReportDocument(id)
        if (!response.success) throw new Error('Report load failed')
        return response.data
      },
      save: async (id, input) => {
        const response = await saveReportVersion(id, input)
        if (!response.success) throw new Error('Report save failed')
        return response.data
      },
      export: exportReportDocument,
    }, state))
  }
  return sessions.get(messageId)!
}

export function useReportDocument(messageId: MaybeRefOrGetter<string>) {
  const current = computed(() => sessionFor(toValue(messageId)))
  const snapshot = computed(() => current.value.state.snapshot)
  const refresh = () => current.value.refresh()
  const save = (input: ReportSaveInput) => current.value.save(input)
  async function exportSaved(format: ReportFormat) {
    const { content, blob } = await current.value.exportSaved(format)
    downloadReportBlob(blob, content.title, format)
  }
  return { snapshot, loading: computed(() => current.value.state.loading), saving: computed(() => current.value.state.saving), error: computed(() => current.value.state.error), refresh, save, exportSaved }
}
