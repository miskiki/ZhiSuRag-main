import { get, getDown, post } from '@/utils/request'
import type { ReportContent, ReportFormat } from '@/types/report'

const byMessage = (messageId: string) => `/api/v1/report-documents/by-message/${encodeURIComponent(messageId)}`
type Response<T> = { success: boolean; data: T }

export const getReportDocument = (messageId: string) => get<Response<ReportContent>>(byMessage(messageId))
export const saveReportVersion = (messageId: string, input: { base_revision: number; title: string; body_markdown: string }) =>
  post<Response<ReportContent>>(`${byMessage(messageId)}/versions`, input)
export const exportReportDocument = (messageId: string, format: ReportFormat, revision?: number) =>
  getDown(`${byMessage(messageId)}/export?format=${format}${revision === undefined ? '' : `&revision=${revision}`}`)
export const listReportDocuments = (page = 1, pageSize = 20) =>
  get<Response<{ items: ReportContent[]; total: number }>>(`/api/v1/report-documents?page=${page}&page_size=${pageSize}`)
export const listReportVersions = (reportId: string) =>
  get<Response<ReportContent[]>>(`/api/v1/report-documents/${encodeURIComponent(reportId)}/versions`)

export function downloadReportBlob(blob: Blob, title: string, format: ReportFormat) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `${title.replace(/[<>:"/\\|?*\x00-\x1f]/g, '_').slice(0, 120) || 'report'}.${format}`
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
