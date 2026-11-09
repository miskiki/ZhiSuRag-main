export interface ReportSnapshot {
  title: string
  body_markdown: string
  body_hash: string
  template_id?: string
}

export interface ReportContent extends ReportSnapshot {
  report_id?: string
  message_id: string
  session_id: string
  revision: number
  saved: boolean
  updated_at?: string
}

export interface ReportSource {
  message_id: string
  report_id?: string
  revision: number
  body_hash: string
}

export type ReportFormat = 'docx' | 'pdf'
