import { excelPage, readPreviewWorkbook } from '../utils/excelPreview'

let workbook: ReturnType<typeof readPreviewWorkbook> | undefined
self.onmessage = (event: MessageEvent) => {
  const { id, type, bytes, fileType, sheet = 0, rowPage = 1, columnPage = 1 } = event.data
  try {
    if (type === 'load') workbook = readPreviewWorkbook(bytes, fileType)
    if (!workbook) throw new Error('Workbook not loaded')
    self.postMessage({ id, page: excelPage(workbook, sheet, rowPage, columnPage), sheets: workbook.SheetNames })
  } catch (error) {
    self.postMessage({ id, error: error instanceof Error ? error.message : String(error) })
  }
}
