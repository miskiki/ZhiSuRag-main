/** Fired after a document/KB mutation that can change storage usage. */
export const STORAGE_CHANGED_EVENT = 'zhishu:storage-changed'

export function notifyStorageChanged(): void {
  if (typeof window === 'undefined') return
  window.dispatchEvent(new Event(STORAGE_CHANGED_EVENT))
}
