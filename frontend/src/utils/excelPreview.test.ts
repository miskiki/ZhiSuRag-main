import assert from 'node:assert/strict'
import test from 'node:test'
import * as XLSX from 'xlsx'
import { excelPage, readPreviewWorkbook } from './excelPreview'

test('bounds wide/long sheets and exposes every row, column and sheet through pages', () => {
  const wb=XLSX.utils.book_new()
  XLSX.utils.book_append_sheet(wb,XLSX.utils.aoa_to_sheet(Array.from({length:205},(_,r)=>Array.from({length:123},(_,c)=>`r${r}c${c}`))), 'Sheet <one>')
  XLSX.utils.book_append_sheet(wb,XLSX.utils.aoa_to_sheet([['金额（元）',42]]),'第二张表')
  const parsed=readPreviewWorkbook(XLSX.write(wb,{type:'array',bookType:'xlsx'}),'xlsx')
  const first=excelPage(parsed,0,1,1)
  assert.equal(first.rows,205);assert.equal(first.columns,123)
  assert.ok((first.html.match(/<td\b/g)||[]).length<=5000)
  assert.ok(!first.html.includes('r204c122'))
  const last=excelPage(parsed,0,3,3)
  assert.match(last.html,/r204c122/);assert.equal(last.rowPage,3);assert.equal(last.columnPage,3)
  assert.match(excelPage(parsed,1,1,1).html,/金额（元）/)
})

test('clips merged cells at page boundaries without losing their label',()=>{
  const sheet=XLSX.utils.aoa_to_sheet([['合并字段']]);sheet['!ref']='A1:B105';sheet['!merges']=[XLSX.utils.decode_range('A1:B105')]
  const wb=XLSX.utils.book_new();XLSX.utils.book_append_sheet(wb,sheet,'Sheet')
  const page=excelPage(wb,0,2,1)
  assert.match(page.html,/合并字段/);assert.match(page.html,/rowspan="5"/)
})

test('supports UTF-8 CSV and clamps invalid pages, including empty sheets',()=>{
  const wb=readPreviewWorkbook(new TextEncoder().encode('姓名,金额\n示例,25').buffer,'csv')
  assert.match(excelPage(wb,0,-1,999).html,/示例/)
  const empty=XLSX.utils.book_new();XLSX.utils.book_append_sheet(empty,{},'empty')
  assert.equal(excelPage(empty,0,1,1).rows,0)
})
