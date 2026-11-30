export function onUserIdentityChange(
  previousUserId: string | undefined,
  nextUserId: string,
  onChange: () => void,
): void {
  if (previousUserId !== nextUserId) onChange()
}

export function onTenantScopeChange(
  previousTenantId: number | null,
  nextTenantId: number | null,
  onChange: () => void,
): void {
  if (previousTenantId !== nextTenantId) onChange()
}
