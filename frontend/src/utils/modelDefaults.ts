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
 * Preference order: the shared platform default, workspace default,
 * first workspace model, then first active shared model.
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
  const platform = defaults.filter(model => model.is_builtin)
    .map(model => model.id?.trim() || '').sort()[0]
  const pick = defaults.find(model => !model.is_builtin)
    ?? active.find(model => !model.is_builtin)
    ?? active[0]
  return platform ?? pick?.id?.trim() ?? null
}
