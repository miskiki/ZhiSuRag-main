import { ref } from 'vue'
import { loadPreference, savePreference, migratePreferencesIntoUser } from './preferenceStorage'

export type FontSizeKey = 'small' | 'normal' | 'large'

// Both font families are fixed to the existing system defaults for all users.
// Previously saved family preferences remain in storage but are not applied.
export const SANS_STACKS = {
  system: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif',
} as const
export const MONO_STACKS = {
  system: 'ui-monospace, SFMono-Regular, "SF Mono", Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace',
} as const

export const FONT_SCALES: Record<FontSizeKey, number> = {
  small: 0.875,
  normal: 1,
  large: 1.125,
}

const SIZE_KEY = 'font_size'
const isFontSizeKey = (value: string | null): value is FontSizeKey =>
  value === 'small' || value === 'normal' || value === 'large'

function loadSize(): FontSizeKey {
  const value = loadPreference(SIZE_KEY)
  return isFontSizeKey(value) ? value : 'normal'
}

const currentSize = ref<FontSizeKey>(loadSize())

function applyFont() {
  const root = document.documentElement
  if (!root) return
  root.style.setProperty('--app-font-family', SANS_STACKS.system)
  root.style.setProperty('--app-font-family-mono', MONO_STACKS.system)
  // Zoom applies to existing pixel-sized text and controls throughout the UI.
  root.style.setProperty('zoom', String(FONT_SCALES[currentSize.value]))
}

export function useFont() {
  function setFontSize(key: FontSizeKey): boolean {
    if (!isFontSizeKey(key)) return false
    currentSize.value = key
    savePreference(SIZE_KEY, key)
    applyFont()
    return true
  }

  return { currentSize, setFontSize }
}

/** Apply default families and the user's saved size before mount. */
export function initFont() {
  applyFont()
}

/** Re-read the size after login or logout; families always stay at defaults. */
export function reloadFontFromStorage() {
  migratePreferencesIntoUser()
  currentSize.value = loadSize()
  applyFont()
}
