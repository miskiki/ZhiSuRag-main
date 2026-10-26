/**
 * Storage helpers shared by the tenant settings page and the sidebar widget.
 * Keep the math in one place so the two surfaces never disagree.
 */
export function formatBytes(bytes: number | null | undefined): string {
  const value = Number(bytes) || 0
  if (value <= 0) return '0 B'

  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB']
  const index = Math.floor(Math.log(value) / Math.log(k))
  return `${parseFloat((value / Math.pow(k, index)).toFixed(2))} ${sizes[index]}`
}

/** Percentage in [0, 100]; 0 (not a division error) when quota is unlimited. */
export function getUsagePercentage(
  used: number | null | undefined,
  quota: number | null | undefined,
): number {
  const total = Number(quota) || 0
  if (total <= 0) return 0
  const percentage = ((Number(used) || 0) / total) * 100
  return Math.min(Math.round(percentage * 100) / 100, 100)
}
