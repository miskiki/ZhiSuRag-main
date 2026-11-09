import type { ReportContent, ReportFormat } from '../types/report'

export interface ReportSaveInput { base_revision: number; title: string; body_markdown: string }
export interface ReportDocumentState { snapshot: ReportContent | null; loading: boolean; saving: boolean; error: unknown }
interface Transport {
  load(messageId: string): Promise<ReportContent>
  save(messageId: string, input: ReportSaveInput): Promise<ReportContent>
  export(messageId: string, format: ReportFormat, revision: number): Promise<Blob>
}

export function createReportDocumentSession(messageId: string, transport: Transport,
  state: ReportDocumentState = { snapshot: null, loading: false, saving: false, error: null }) {
  let generation = 0
  async function refresh() {
    const request = ++generation
    state.loading = true
    state.error = null
    try {
      const content = await transport.load(messageId)
      if (generation === request) state.snapshot = content
      return content
    } catch (error) {
      if (generation === request) state.error = error
      throw error
    } finally { if (generation === request) state.loading = false }
  }
  async function save(input: ReportSaveInput) {
    state.saving = true
    ++generation
    state.loading = false
    try {
      const content = await transport.save(messageId, input)
      state.snapshot = content
      return content
    } finally { state.saving = false }
  }
  async function exportSaved(format: ReportFormat) {
    const content = await refresh()
    const blob = await transport.export(messageId, format, content.revision)
    return { content, blob }
  }
  return { state, refresh, save, exportSaved }
}
