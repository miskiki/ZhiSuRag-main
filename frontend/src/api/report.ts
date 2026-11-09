import { get, getDown, post, postUpload } from '@/utils/request'

/** 任务状态。与服务端 app.Status 保持一致。 */
export type ReportStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'paused' | 'needs_review' | 'export_incomplete'

export interface ReportStats {
  tables: number
  fields_sql: number
  fields_derived: number
  fields_missing: number
  sections: number
  sections_skipped: number
  problems: number
  fields_failed?: number
  sections_pending?: number
  needs_review?: boolean
  exports_failed?: string[]
}

export interface ReportArtifact {
  format: string
  name: string
  size: number
}

export interface ReportRequest {
  template_id: string
  title: string
  period?: string
  region?: string
  publisher?: string
  data_cutoff?: string
  formats: string[]
}

export interface ReportTask {
  id: string
  status: ReportStatus
  stage: string
  progress: number
  stage_done?: number
  stage_total?: number
  revision?: number
  message: string
  request: ReportRequest
  source_files?: string[]
  stats: ReportStats
  artifacts?: ReportArtifact[]
  error?: string
  created_at: string
  started_at?: string
  finished_at?: string
}

export interface ReportListPayload {
  items: ReportTask[]
  templates: string[]
}

export const listReports = (): Promise<{ success: boolean; data: ReportListPayload }> =>
  get('/api/v1/reports')

export const getReport = (id: string): Promise<{ success: boolean; data: ReportTask }> =>
  get(`/api/v1/reports/${encodeURIComponent(id)}`)

export const changeReportTask = (id: string, action: 'pause' | 'retry'): Promise<{ success: boolean; data: ReportTask }> =>
  post(`/api/v1/reports/${encodeURIComponent(id)}/${action}`, {})

export interface ReportChapter {
  index: number
  title: string
}

export interface ReportChapters {
  revision: number
  chapters: ReportChapter[]
  text?: string
  history?: { revision: number; artifacts: ReportArtifact[] }[]
}

export const getReportChapters = (id: string, index?: number): Promise<{ success: boolean; data: ReportChapters }> =>
  get(`/api/v1/reports/${encodeURIComponent(id)}/chapters${index == null ? '' : '?index=' + encodeURIComponent(index)}`)

export const saveReportChapter = (id: string, chapter: { index: number; revision: number; text: string }): Promise<{ success: boolean; data: ReportTask }> =>
  post(`/api/v1/reports/${encodeURIComponent(id)}/chapters`, chapter)

type TaskMessage = {
  report_job_id?: unknown
  agent_steps?: unknown
}

export function reportTaskID(value: unknown): string {
  const message = value && typeof value === 'object' ? value as TaskMessage : undefined
  if (typeof message?.report_job_id === 'string') return message.report_job_id
  if (!Array.isArray(message?.agent_steps)) return ''
  for (const step of message.agent_steps) {
    for (const call of Array.isArray(step?.tool_calls) ? step.tool_calls : []) {
      const id = call?.result?.data?.report_job_id
      if (call?.name === 'report_task' && typeof id === 'string') return id
    }
  }
  return ''
}

/**
 * 提交生成任务。上传文件与知识库文件都走同一个 multipart 请求：
 * 前者放 files，后者把 ID 数组序列化进 knowledge_ids。
 */
export function createReport(
  form: FormData,
  onUploadProgress?: (event: any) => void,
): Promise<{ success: boolean; data: ReportTask }> {
  return postUpload('/api/v1/reports', form, onUploadProgress)
}

/** 下载产物。返回 Blob，由调用方触发浏览器保存。 */
export const downloadReport = (id: string, format: string, revision?: number): Promise<Blob> =>
  getDown(`/api/v1/reports/${encodeURIComponent(id)}/download?format=${encodeURIComponent(format)}${revision ? '&revision=' + encodeURIComponent(revision) : ''}`)

/** 触发浏览器保存。放在这里是为了让页面少碰 DOM。 */
export function saveBlob(blob: Blob, fileName: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = fileName
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  // 立刻 revoke 会让部分浏览器来不及发起下载，留一拍。
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
