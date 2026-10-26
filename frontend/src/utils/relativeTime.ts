type Translate = (key: string, params?: Record<string, unknown>) => string

const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

/**
 * Format an ISO timestamp for the activity timeline. Short ranges use
 * localized relative phrases; anything older than a week falls back to a
 * locale-aware date so the card never shows "37 天前".
 */
export function formatRelativeTime(
  iso: string | null | undefined,
  t: Translate,
  locale = 'zh-CN',
  now = Date.now(),
): string {
  if (!iso) return ''
  const timestamp = new Date(iso).getTime()
  if (Number.isNaN(timestamp)) return ''
  const diff = Math.max(0, now - timestamp)

  if (diff < MINUTE) return t('workbench.time.justNow')
  if (diff < HOUR) return t('workbench.time.minutesAgo', { n: Math.floor(diff / MINUTE) })
  if (diff < DAY) return t('workbench.time.hoursAgo', { n: Math.floor(diff / HOUR) })
  if (diff < 2 * DAY) return t('workbench.time.yesterday')
  if (diff < 7 * DAY) return t('workbench.time.daysAgo', { n: Math.floor(diff / DAY) })

  try {
    return new Intl.DateTimeFormat(locale, { month: 'short', day: 'numeric' }).format(new Date(timestamp))
  } catch {
    return new Date(timestamp).toISOString().slice(0, 10)
  }
}

/** True when the timestamp is on the viewer's local calendar day. */
export function isToday(iso: string | null | undefined, now = new Date()): boolean {
  if (!iso) return false
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return false
  return date.getFullYear() === now.getFullYear()
    && date.getMonth() === now.getMonth()
    && date.getDate() === now.getDate()
}
