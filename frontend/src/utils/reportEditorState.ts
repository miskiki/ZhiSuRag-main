import { marked } from 'marked'
import type { ReportContent } from '../types/report'

export const createReportDraft = (snapshot: ReportContent) => ({ title: snapshot.title, markdown: snapshot.body_markdown })
export const hasReportChanges = (snapshot: ReportContent, draft: { title: string; markdown: string }) =>
  snapshot.title !== draft.title || snapshot.body_markdown !== draft.markdown
export const reportExportRevision = (snapshot: ReportContent) => snapshot.revision

export interface ReportSection { title: string; level: number; start: number; end: number }

// Only top-level lexer tokens are sections; fenced code, tables and quotes are opaque.
export function reportSections(markdown: string): ReportSection[] {
  const headings: ReportSection[] = []
  const normalized = markdown.replace(/\r\n?/g, '\n')
  const originalOffsets: number[] = []
  for (let i = 0; i < markdown.length; i++) {
    originalOffsets.push(i)
    if (markdown[i] === '\r' && markdown[i + 1] === '\n') i++
  }
  originalOffsets.push(markdown.length)
  let offset = 0
  for (const token of marked.lexer(normalized)) {
    // Reference definitions may be consumed into lexer.links rather than tokens.
    const tokenStart = normalized.indexOf(token.raw, offset)
    if (tokenStart < 0) continue
    if (token.type === 'heading') headings.push({ title: token.text, level: token.depth, start: originalOffsets[tokenStart]!, end: markdown.length })
    offset = tokenStart + token.raw.length
  }
  for (let i = 0; i < headings.length; i++) {
    const next = headings.slice(i + 1).find(heading => heading.level <= headings[i]!.level)
    headings[i]!.end = next?.start ?? markdown.length
  }
  return headings
}

export function moveReportSection(markdown: string, start: number, direction: -1 | 1): string {
  const sections = reportSections(markdown)
  const current = sections.find(section => section.start === start)
  if (!current) return markdown
  const siblings = sections.filter(section => section.level === current.level)
  const index = siblings.indexOf(current)
  const sibling = siblings[index + direction]
  if (!sibling) return markdown
  // Do not move across a different parent.
  const left = Math.min(current.start, sibling.start)
  const right = Math.max(current.end, sibling.end)
  if (sections.some(section => section.start > left && section.start < right && section.level < current.level)) return markdown
  const join = (...parts: string[]) => parts.filter(Boolean).reduce((result, part) => result + (result && !result.endsWith('\n') && !part.startsWith('\n') ? '\n' : '') + part, '')
  if (direction < 0) return join(markdown.slice(0, sibling.start), markdown.slice(current.start, current.end), markdown.slice(sibling.start, current.start), markdown.slice(current.end))
  return join(markdown.slice(0, current.start), markdown.slice(current.end, sibling.end), markdown.slice(current.start, current.end), markdown.slice(sibling.end))
}

export function deleteReportSection(markdown: string, start: number): string {
  const section = reportSections(markdown).find(item => item.start === start)
  return section ? markdown.slice(0, section.start) + markdown.slice(section.end) : markdown
}
