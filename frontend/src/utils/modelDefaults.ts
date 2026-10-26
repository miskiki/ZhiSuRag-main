export interface ModelDefaultCandidate {
  id?: string
  type: string
  status?: string
  is_default?: boolean
  /** Shared models (is_builtin) are usable from every workspace. */
  is_builtin?: boolean
}

/**
 * Pick a creation-time model.
 *
 * Preference order: the workspace's own default → the shared (platform)
 * default → the first workspace-owned model → the first active model. The
 * workspace's own choice wins so a space can override the platform default
 * without the two fighting over list order.
 */
export function selectInitialModelId(
  models: readonly ModelDefaultCandidate[],
  modelType: string,
): string | null {
  const active = models.filter(
    model => Boolean(model.id?.trim())
      && model.type === modelType
      && (!model.status || model.status === 'active'),
  )
  const defaults = active.filter(model => model.is_default)
  const pick = defaults.find(model => !model.is_builtin)
    ?? defaults.find(model => model.is_builtin)
    ?? active.find(model => !model.is_builtin)
    ?? active[0]
  return pick?.id?.trim() ?? null
}
