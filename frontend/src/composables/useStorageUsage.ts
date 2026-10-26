import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { getCurrentUser } from '@/api/auth'
import { useAuthStore } from '@/stores/auth'
import { formatBytes, getUsagePercentage } from '@/utils/storage'
import { STORAGE_CHANGED_EVENT } from '@/utils/storageEvents'

const REFRESH_THROTTLE_MS = 5_000
const PERIODIC_REFRESH_MS = 60_000

/**
 * Live storage usage for the active workspace. The sidebar is outside every
 * page, so it refreshes on mount, on tenant change, on window focus and after
 * document/KB mutations (STORAGE_CHANGED_EVENT) instead of only at login.
 */
export function useStorageUsage() {
  const authStore = useAuthStore()
  const used = ref(0)
  const quota = ref(0)
  const loading = ref(false)

  let lastFetchedAt = 0
  let inflight: Promise<void> | null = null
  let intervalId: number | null = null

  const percentage = computed(() => getUsagePercentage(used.value, quota.value))
  const unlimited = computed(() => !quota.value || quota.value <= 0)
  const usedLabel = computed(() => formatBytes(used.value))
  const quotaLabel = computed(() => formatBytes(quota.value))

  const seedFromStore = () => {
    const tenant = authStore.tenant
    if (tenant && String(tenant.id) === String(authStore.effectiveTenantId)) {
      used.value = Number(tenant.storage_used) || 0
      quota.value = Number(tenant.storage_quota) || 0
    } else {
      used.value = 0
      quota.value = 0
    }
  }

  const refresh = async (force = false): Promise<void> => {
    if (inflight) return inflight
    if (!force && Date.now() - lastFetchedAt < REFRESH_THROTTLE_MS) return

    const targetTenantId = authStore.effectiveTenantId
    loading.value = true
    inflight = (async () => {
      try {
        const response = await getCurrentUser()
        const tenant = response?.data?.tenant
        if (!response?.success || !tenant) return
        // Ignore a response that raced a workspace switch.
        if (String(authStore.effectiveTenantId) !== String(targetTenantId)) return
        used.value = Number(tenant.storage_used) || 0
        quota.value = Number(tenant.storage_quota) || 0
        lastFetchedAt = Date.now()
      } catch {
        // Keep the last known value; the widget is informational.
      } finally {
        loading.value = false
        inflight = null
      }
    })()
    return inflight
  }

  const onVisibilityChange = () => {
    if (!document.hidden) void refresh(false)
  }
  const onStorageChanged = () => {
    void refresh(true)
  }

  watch(() => authStore.effectiveTenantId, () => {
    seedFromStore()
    void refresh(true)
  })

  onMounted(() => {
    seedFromStore()
    void refresh(true)
    document.addEventListener('visibilitychange', onVisibilityChange)
    window.addEventListener(STORAGE_CHANGED_EVENT, onStorageChanged)
    intervalId = window.setInterval(() => {
      if (!document.hidden) void refresh(false)
    }, PERIODIC_REFRESH_MS)
  })

  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', onVisibilityChange)
    window.removeEventListener(STORAGE_CHANGED_EVENT, onStorageChanged)
    if (intervalId !== null) {
      window.clearInterval(intervalId)
      intervalId = null
    }
  })

  return { used, quota, percentage, unlimited, usedLabel, quotaLabel, loading, refresh }
}
