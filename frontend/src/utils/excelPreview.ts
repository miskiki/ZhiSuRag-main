import * as XLSX from 'xlsx'
import { EXCEL_PREVIEW_ROWS, EXCEL_PREVIEW_COLUMNS, type ExcelPreviewPage } from './excelPreviewTypes'

export function readPreviewWorkbook(bytes: ArrayBuffer, fileType: string): XLSX.WorkBook {
  if (fileType.toLowerCase() !== 'csv') return XLSX.read(bytes, { type: 'array' })
  let text: string
  try { text = new TextDecoder('utf-8', { fatal: true }).decode(bytes) }
  catch { text = new TextDecoder('gbk').decode(bytes) }
  return XLSX.read(text, { type: 'string' })
}

// Copy only the visible cells, not the entire worksheet. This bounds both the
// worker response and the DOM/sanitization cost on the main thread.
export function excelPage(book: XLSX.WorkBook, sheetIndex: number, rowPage: number, columnPage: number): ExcelPreviewPage {
  const sheet = book.Sheets[book.SheetNames[sheetIndex]]
  if (!sheet) throw new Error('Worksheet not found')
  if (!sheet['!ref']) return { html: '', rows: 0, columns: 0, rowPage: 1, columnPage: 1 }
  const bounds = XLSX.utils.decode_range(sheet['!ref'])
  const rows = bounds.e.r - bounds.s.r + 1, columns = bounds.e.c - bounds.s.c + 1
  rowPage = Math.max(1, Math.min(Math.floor(rowPage) || 1, Math.ceil(rows / EXCEL_PREVIEW_ROWS)))
  columnPage = Math.max(1, Math.min(Math.floor(columnPage) || 1, Math.ceil(columns / EXCEL_PREVIEW_COLUMNS)))
  const range = {
    s: { r: bounds.s.r + (rowPage - 1) * EXCEL_PREVIEW_ROWS, c: bounds.s.c + (columnPage - 1) * EXCEL_PREVIEW_COLUMNS },
    e: { r: Math.min(bounds.e.r, bounds.s.r + rowPage * EXCEL_PREVIEW_ROWS - 1), c: Math.min(bounds.e.c, bounds.s.c + columnPage * EXCEL_PREVIEW_COLUMNS - 1) },
  }
  const page: XLSX.WorkSheet = { '!ref': XLSX.utils.encode_range(range) }
  for (let r = range.s.r; r <= range.e.r; r++) {
    for (let c = range.s.c; c <= range.e.c; c++) {
      const key = XLSX.utils.encode_cell({ r, c })
      if (sheet[key]) page[key] = sheet[key]
    }
  }
  page['!merges'] = []
  for (const merge of sheet['!merges'] || []) {
    const clipped = { s: { r: Math.max(range.s.r, merge.s.r), c: Math.max(range.s.c, merge.s.c) }, e: { r: Math.min(range.e.r, merge.e.r), c: Math.min(range.e.c, merge.e.c) } }
    if (clipped.s.r > clipped.e.r || clipped.s.c > clipped.e.c) continue
    page['!merges'].push(clipped)
    const anchor = sheet[XLSX.utils.encode_cell(merge.s)]
    if (anchor) page[XLSX.utils.encode_cell(clipped.s)] = anchor
  }
  return { html: XLSX.utils.sheet_to_html(page), rows, columns, rowPage, columnPage }
}
