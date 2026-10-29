export const EXCEL_PREVIEW_ROWS = 100
export const EXCEL_PREVIEW_COLUMNS = 50
export interface ExcelPreviewPage {
  html: string
  rows: number
  columns: number
  rowPage: number
  columnPage: number
}
