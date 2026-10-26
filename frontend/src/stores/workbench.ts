import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getWorkbench, type WorkbenchData } from '@/api/workbench'

const WORKBENCH_TTL_MS = 60_000

/**
 * Tenant-scoped workbench payload with a 60s TTL. A failed refresh keeps the
 * previous payload so the page can degrade to "data may be stale" instead of
 * blanking the whole dashboard.
 */
export const useWorkbenchStore = defineStore('workbench', () => {
  const data = ref<WorkbenchData | null>(null)
  const loading = ref(false)
  const error = ref(false)
  const fetchedAt = ref(0)

  let inflight: Promise<void> | null = null

  const load = async (): Promise<void> => {
    if (inflight) return inflight
    loading.value = true
    error.value = false
    inflight = (async () => {
      try {
        data.value = await getWorkbench()
        fetchedAt.value = Date.now()
      } catch (err) {
        console.error('[workbench] load failed', err)
        error.value = true
      } finally {
        loading.value = false
        inflight = null
      }
    })()
    return inflight
  }

  const ensureLoaded = async (force = false): Promise<void> => {
    if (!force && data.value && Date.now() - fetchedAt.value < WORKBENCH_TTL_MS) {
      return
    }
    await load()
  }

  const refresh = (): Promise<void> => load()

  const invalidate = (): void => {
    fetchedAt.value = 0
  }

  return {
    data,
    loading,
    error,
    fetchedAt,
    ensureLoaded,
    refresh,
    invalidate,
  }
})
