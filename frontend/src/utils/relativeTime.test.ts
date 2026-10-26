import assert from 'node:assert/strict'
import test from 'node:test'

import { formatRelativeTime, isToday } from './relativeTime'

const t = (key: string, params?: Record<string, unknown>) =>
  params ? `${key}:${JSON.stringify(params)}` : key

const now = new Date('2026-10-26T10:00:00+08:00').getTime()

test('relative time covers just now, minutes, hours, yesterday and days', () => {
  assert.equal(formatRelativeTime(new Date(now - 10_000).toISOString(), t, 'zh-CN', now), 'workbench.time.justNow')
  assert.equal(formatRelativeTime(new Date(now - 5 * 60_000).toISOString(), t, 'zh-CN', now), 'workbench.time.minutesAgo:{"n":5}')
  assert.equal(formatRelativeTime(new Date(now - 3 * 3_600_000).toISOString(), t, 'zh-CN', now), 'workbench.time.hoursAgo:{"n":3}')
  assert.equal(formatRelativeTime(new Date(now - 26 * 3_600_000).toISOString(), t, 'zh-CN', now), 'workbench.time.yesterday')
  assert.equal(formatRelativeTime(new Date(now - 3 * 86_400_000).toISOString(), t, 'zh-CN', now), 'workbench.time.daysAgo:{"n":3}')
})

test('relative time falls back to a locale date after a week', () => {
  const value = formatRelativeTime('2026-09-01T10:00:00+08:00', t, 'en-US', now)
  assert.match(value, /Sep/)
})

test('invalid or empty timestamps return an empty string', () => {
  assert.equal(formatRelativeTime('', t, 'zh-CN', now), '')
  assert.equal(formatRelativeTime('not-a-date', t, 'zh-CN', now), '')
})

test('isToday compares the local calendar day', () => {
  assert.equal(isToday(new Date(2026, 9, 26, 1).toISOString(), new Date(2026, 9, 26, 20)), true)
  assert.equal(isToday(new Date(2026, 9, 25, 23).toISOString(), new Date(2026, 9, 26, 20)), false)
})
